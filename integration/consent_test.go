//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// consentService는 테스트가 layout.ConsentPort에 띄우는 승인 서비스다. use로 CONSENT_UI_URL 값을 바꾼다.
type consentService struct{ handler atomic.Pointer[http.Handler] }

func (c *consentService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	(*c.handler.Load()).ServeHTTP(w, r)
}

// use는 이후 요청을 CONSENT_UI_URL이 uiURL인 승인 서비스로 처리한다.
func (c *consentService) use(uiURL string) {
	c.useUpstreams(uiURL, consent.LocalUpstreams())
}

// useUpstreams는 이후 요청을 CONSENT_UI_URL이 uiURL이고 upstreams를 호출하는 승인 서비스로 처리한다.
func (c *consentService) useUpstreams(uiURL string, upstreams consent.Upstreams) {
	h := consent.New(uiURL, upstreams).Handler()
	c.handler.Store(&h)
}

var consentServer = &consentService{}

// startConsent는 CONSENT_UI_URL 없는 승인 서비스를 띄운다. 테스트가 끝나면 닫는다.
func startConsent(t *testing.T) {
	t.Helper()
	consentServer.use("")
	serve(t, layout.ConsentPort, consentServer)
}

// newNamedMember는 Kratos 관리 API로 이름이 name이고 인증한 주소의 회원 identity를 만들고 그 이메일과 id를 반환한다.
func newNamedMember(t *testing.T, name string) (email, id string) {
	t.Helper()
	email = memberEmail()
	body, _ := json.Marshal(map[string]any{
		"schema_id":            "default",
		"traits":               map[string]any{"email": email, "name": name},
		"credentials":          map[string]any{"password": map[string]any{"config": map[string]any{"password": password}}},
		"verifiable_addresses": []any{map[string]any{"value": email, "via": "email", "verified": true, "status": "completed"}},
	})
	req, err := http.NewRequestWithContext(t.Context(), "POST", kratosAdmin+"/admin/identities", strings.NewReader(string(body)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var identity struct{ ID string }
	err = json.NewDecoder(resp.Body).Decode(&identity)
	require.NoError(t, err, "회원 identity를 만들지 못함: %d", resp.StatusCode)
	require.Equal(t, 201, resp.StatusCode, "회원 identity를 만들지 못함")
	require.NotEmpty(t, identity.ID, "회원 identity를 만들지 못함")
	return email, identity.ID
}

// consentLocation은 b로 a의 인가 요청을 보내 identifier로 브라우저 로그인한 뒤 Hydra가 이동시키는 승인 주소다.
func (a authorization) consentLocation(t *testing.T, b *browser, identifier string, header http.Header) string {
	t.Helper()
	_, challenge := a.loginChallenge(t, b)
	resp := b.do(t, "GET", locationChange(t, browserLogin(t, b, challenge, identifier, header)), nil, "")
	location := resp.header.Get("Location")
	require.Equal(t, 302, resp.status, "Location %q", location)
	require.True(t, strings.HasPrefix(location, envoyURL+layout.ConsentPath+"?consent_challenge="), "Location %q", location)
	return location
}

// redirected는 b로 address에 GET 요청한 3xx 응답의 Location이다.
func redirected(t *testing.T, b *browser, address string) string {
	t.Helper()
	resp := b.do(t, "GET", address, nil, "")
	require.Equal(t, 3, resp.status/100, "%s 응답 %d %s", address, resp.status, resp.body)
	require.NotEmpty(t, resp.header.Get("Location"), "%s 응답 %d %s", address, resp.status, resp.body)
	return resp.header.Get("Location")
}

// callback은 b로 Hydra 주소 address에 GET 요청해 클라이언트의 redirect_uri로 이동하는 Location의 쿼리 문자열이다.
func callback(t *testing.T, b *browser, address string) url.Values {
	t.Helper()
	location := redirected(t, b, address)
	u, err := url.Parse(location)
	require.NoError(t, err, "Location %q", location)
	require.True(t, strings.HasPrefix(location, hydraCallback+"?"), "Location %q", location)
	return u.Query()
}

// tokens는 토큰 엔드포인트의 응답이다.
type tokens struct {
	AccessToken  string `json:"access_token"`
	IDToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// exchange는 a의 code를 code_verifier와 함께 토큰으로 바꾼다.
func (a authorization) exchange(t *testing.T, code string) tokens {
	t.Helper()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {hydraCallback},
		"client_id": {a.clientID}, "code_verifier": {a.verifier}}.Encode()
	resp := send(t, "POST", "/oauth2/token", http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, form)
	var out tokens
	require.NoError(t, resp.err, "토큰 응답: %+v", resp)
	require.Equal(t, 200, resp.status, "토큰 응답: %+v", resp)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &out), "토큰 응답: %+v", resp)
	require.NotEmpty(t, out.AccessToken, "토큰 응답: %+v", resp)
	return out
}

// assertClaims는 JWT token을 keys로 검증한 클레임이 sub, want와 같은지, want에 없는 ClaimNames가 없는지 검사하고 클레임을 반환한다.
func assertClaims(t *testing.T, token string, keys []map[string]any, sub string, want map[string]any) map[string]any {
	t.Helper()
	var claims map[string]any
	require.NoError(t, verifyRS256(token, keys, &claims))
	require.Equal(t, sub, claims["sub"], "sub")
	for _, name := range consent.ClaimNames {
		got, ok := claims[name]
		require.Equal(t, want[name], got, "%s, 클레임 %v", name, claims)
		require.Equal(t, want[name] != nil, ok, "%s가 있음, 클레임 %v", name, claims)
	}
	return claims
}

func TestEnvoyWithHydraConsentSkip(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys := discovery(t)
	a := newAuthorization(t, true)

	email, memberID := newNamedMember(t, "회원")
	t.Run("skip_consent 클라이언트의 회원 로그인은 승인 화면 없이 코드를 받고, 액세스 토큰과 ID 토큰에 회원 클레임이, 리프레시 토큰이 담긴다", func(t *testing.T) {
		b := newBrowser(t)
		got := a.exchange(t, callback(t, b, redirected(t, b, a.consentLocation(t, b, email, nil))).Get("code"))
		want := map[string]any{"schema_id": "default", "email": email, "email_verified": true, "name": "회원"}
		access := assertClaims(t, got.AccessToken, keys, memberID, want)
		assertClaims(t, got.IDToken, keys, memberID, want)
		aud, _ := access["aud"].([]any)
		require.Contains(t, aud, "app-api", "aud %v, 리프레시 토큰 %q, scope %q", access["aud"], got.RefreshToken, got.Scope)
		require.NotEmpty(t, got.RefreshToken, "리프레시 토큰")
		require.Contains(t, got.Scope, "offline_access", "scope")
	})

	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	guestID := newGuestIdentity(t, handle, "민수")
	t.Run("skip_consent 클라이언트의 게스트 로그인은 액세스 토큰과 ID 토큰에 게스트 schema_id와 이름이 담기고 email 없이 email_verified가 false다", func(t *testing.T) {
		b := newBrowser(t)
		location := a.consentLocation(t, b, handle, http.Header{"X-Turnstile-Token": {"accept-consent-" + handle}})
		got := a.exchange(t, callback(t, b, redirected(t, b, location)).Get("code"))
		want := map[string]any{"schema_id": "guest", "email_verified": false, "name": "민수"}
		assertClaims(t, got.AccessToken, keys, guestID, want)
		assertClaims(t, got.IDToken, keys, guestID, want)
	})
}

// consentAPI는 b(nil이면 쿠키 없이)로 승인 서비스의 path에 요청한다.
func consentAPI(t *testing.T, b *browser, method, path, body string) reply {
	t.Helper()
	header := http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json"}}
	if b == nil {
		return send(t, method, path, header, body)
	}
	return b.do(t, method, envoyURL+path, header, body)
}

// challengeOf는 address의 consent_challenge다.
func challengeOf(t *testing.T, address string) string {
	t.Helper()
	u, err := url.Parse(address)
	require.NoError(t, err, "주소 %q", address)
	require.NotEmpty(t, u.Query().Get("consent_challenge"), "주소 %q", address)
	return u.Query().Get("consent_challenge")
}

func TestEnvoyWithHydraConsentScreen(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	const screen = "https://app.example.com/consent"
	consentServer.use(screen)
	t.Cleanup(func() { consentServer.use("") })
	a := newAuthorization(t, false)
	email, _ := newNamedMember(t, "회원")
	otherEmail, _ := newNamedMember(t, "다른 회원")
	b, other := newBrowser(t), newBrowser(t)
	login := browserLogin(t, other, "", otherEmail, nil)
	require.Equal(t, 200, login.status, "다른 회원 로그인 응답: %s", login.body)

	var challenge string
	t.Run("승인이 필요한 클라이언트의 승인 주소는 CONSENT_UI_URL에 consent_challenge를 붙인 주소로 이동한다", func(t *testing.T) {
		location := redirected(t, b, a.consentLocation(t, b, email, nil))
		challenge = challengeOf(t, location)
		require.Equal(t, screen+"?consent_challenge="+url.QueryEscape(challenge), location, "Location")
	})

	request := layout.ConsentPath + "/request?" + url.Values{"consent_challenge": {challenge}}.Encode()
	t.Run("승인 요청 조회는 로그인한 회원의 세션에는 클라이언트와 요청한 scope, audience를 반환하고 다른 회원의 세션이나 세션 없는 요청에는 403이다", func(t *testing.T) {
		mine, others, none := consentAPI(t, b, "GET", request, ""), consentAPI(t, other, "GET", request, ""), consentAPI(t, nil, "GET", request, "")
		want := `{"client_id":"` + a.clientID + `","client_name":"","requested_access_token_audience":["app-api"],"requested_scope":["openid","offline_access"]}`
		require.Equal(t, 200, mine.status, "본인 %s, 다른 회원 %d %s, 세션 없음 %d %s", mine.body, others.status, others.body, none.status, none.body)
		require.Equal(t, want, mine.body, "본인")
		require.Equal(t, 403, others.status, "다른 회원: %s", others.body)
		require.Equal(t, 403, none.status, "세션 없음: %s", none.body)
		require.Contains(t, others.body, `"consent_forbidden"`, "다른 회원")
	})

	t.Run("다른 회원의 세션이나 세션 없이 보낸 수락은 403이고, 로그인한 회원이 거부하면 클라이언트는 access_denied를 받는다", func(t *testing.T) {
		accept := `{"consent_challenge":"` + challenge + `","accept":true}`
		others, none := consentAPI(t, other, "POST", layout.ConsentPath, accept), consentAPI(t, nil, "POST", layout.ConsentPath, accept)
		refused := consentAPI(t, b, "POST", layout.ConsentPath, `{"consent_challenge":"`+challenge+`","accept":false}`)
		var out struct {
			RedirectTo string `json:"redirect_to"`
		}
		require.Equal(t, 403, others.status, "다른 회원 %s, 세션 없음 %d, 거부 %d %s", others.body, none.status, refused.status, refused.body)
		require.Equal(t, 403, none.status, "세션 없음: %s", none.body)
		require.Equal(t, 200, refused.status, "거부: %s", refused.body)
		require.NoError(t, json.Unmarshal([]byte(refused.body), &out), "거부: %s", refused.body)
		got := callback(t, b, out.RedirectTo)
		require.Equal(t, "access_denied", got.Get("error"), "클라이언트가 받은 쿼리 %v", got)
		require.Empty(t, got.Get("code"), "클라이언트가 받은 쿼리 %v", got)
	})

	t.Run("Hydra가 알 수 없는 consent_challenge의 조회와 수락은 Hydra의 상태로 invalid_consent_challenge를 반환한다", func(t *testing.T) {
		get := consentAPI(t, b, "GET", layout.ConsentPath+"/request?consent_challenge=unknown", "")
		post := consentAPI(t, b, "POST", layout.ConsentPath, `{"consent_challenge":"unknown","accept":true}`)
		page := send(t, "GET", layout.ConsentPath+"?consent_challenge=unknown", http.Header{}, "")
		t.Logf("조회 %d %s, 수락 %d %s, 승인 주소 %d %s", get.status, get.body, post.status, post.body, page.status, page.body)
		for _, resp := range []reply{get, post, page} {
			require.Equal(t, 4, resp.status/100, "응답 %d %s", resp.status, resp.body)
			require.Contains(t, resp.body, `"invalid_consent_challenge"`)
		}
	})
}

func TestEnvoyWithHydraConsentScreenDecision(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	consentServer.use("https://app.example.com/consent")
	t.Cleanup(func() { consentServer.use("") })
	a := newAuthorization(t, false)
	email, _ := newNamedMember(t, "회원")

	t.Run("로그인한 회원이 수락하면 클라이언트는 코드를 받고 토큰으로 바꾼다", func(t *testing.T) {
		b := newBrowser(t)
		c := challengeOf(t, redirected(t, b, a.consentLocation(t, b, email, nil)))
		accepted := consentAPI(t, b, "POST", layout.ConsentPath, `{"consent_challenge":"`+c+`","accept":true}`)
		var out struct {
			RedirectTo string `json:"redirect_to"`
		}
		require.Equal(t, 200, accepted.status, "수락 응답: %s", accepted.body)
		require.NoError(t, json.Unmarshal([]byte(accepted.body), &out), "수락 응답: %s", accepted.body)
		a.exchange(t, callback(t, b, out.RedirectTo).Get("code"))
	})

	t.Run("CONSENT_UI_URL이 없으면 승인이 필요한 클라이언트는 access_denied를 받는다", func(t *testing.T) {
		consentServer.use("")
		b := newBrowser(t)
		got := callback(t, b, redirected(t, b, a.consentLocation(t, b, email, nil)))
		require.Equal(t, "access_denied", got.Get("error"), "클라이언트가 받은 쿼리 %v", got)
		require.Empty(t, got.Get("code"), "클라이언트가 받은 쿼리 %v", got)
	})
}

// setState는 Kratos 관리 API로 identity id의 state를 state로 바꾼다.
func setState(t *testing.T, id, state string) {
	t.Helper()
	patch := `[{"op":"replace","path":"/state","value":"` + state + `"}]`
	require.Equal(t, 200, kratosAdminDo(t, "PATCH", "/admin/identities/"+id, patch), "state %s 변경 응답", state)
}

func TestEnvoyWithHydraConsentAccount(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	a := newAuthorization(t, true)

	t.Run("로그인 뒤 승인 주소로 가기 전에 identity를 비활성으로 바꾸면 skip_consent 클라이언트는 코드 없이 access_denied를 받는다", func(t *testing.T) {
		email, id := newNamedMember(t, "회원")
		b := newBrowser(t)
		location := a.consentLocation(t, b, email, nil)
		setState(t, id, "inactive")
		got := callback(t, b, redirected(t, b, location))
		require.Equal(t, "access_denied", got.Get("error"), "클라이언트가 받은 쿼리 %v", got)
		require.Empty(t, got.Get("code"), "클라이언트가 받은 쿼리 %v", got)
	})

	t.Run("로그인 뒤 승인 주소로 가기 전에 identity를 삭제하면 skip_consent 클라이언트는 코드 없이 access_denied를 받는다", func(t *testing.T) {
		email, id := newNamedMember(t, "회원")
		b := newBrowser(t)
		location := a.consentLocation(t, b, email, nil)
		require.Equal(t, 204, kratosAdminDo(t, "DELETE", "/admin/identities/"+id, ""), "삭제 응답")
		got := callback(t, b, redirected(t, b, location))
		require.Equal(t, "access_denied", got.Get("error"), "클라이언트가 받은 쿼리 %v", got)
		require.Empty(t, got.Get("code"), "클라이언트가 받은 쿼리 %v", got)
	})

	t.Run("승인 화면에서 수락하기 전에 identity를 비활성으로 바꾸면 Kratos가 그 세션을 인정하지 않아 수락은 403 consent_forbidden이다", func(t *testing.T) {
		consentServer.use("https://app.example.com/consent")
		t.Cleanup(func() { consentServer.use("") })
		screen := newAuthorization(t, false)
		email, id := newNamedMember(t, "회원")
		b := newBrowser(t)
		c := challengeOf(t, redirected(t, b, screen.consentLocation(t, b, email, nil)))
		setState(t, id, "inactive")
		accepted := consentAPI(t, b, "POST", layout.ConsentPath, `{"consent_challenge":"`+c+`","accept":true}`)
		require.Equal(t, 403, accepted.status, "수락 응답: %s", accepted.body)
		require.Contains(t, accepted.body, `"consent_forbidden"`, "수락 응답")
	})
}

// testEnvDuration은 test.env에 적힌 name의 기간이다.
func testEnvDuration(t *testing.T, name string) time.Duration {
	t.Helper()
	data, err := os.ReadFile("test.env")
	require.NoError(t, err)
	for line := range strings.Lines(string(data)) {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), name+"="); ok {
			d, err := time.ParseDuration(value)
			require.NoError(t, err)
			return d
		}
	}
	require.Failf(t, "test.env에 값이 없음", "%s", name)
	return 0
}

// lifetime은 JWT token을 keys로 검증한 클레임의 exp - iat다.
func lifetime(t *testing.T, token string, keys []map[string]any) time.Duration {
	t.Helper()
	var claims struct {
		Exp int64 `json:"exp"`
		Iat int64 `json:"iat"`
	}
	require.NoError(t, verifyRS256(token, keys, &claims))
	return time.Duration(claims.Exp-claims.Iat) * time.Second
}

func TestEnvoyWithHydraTokenLifetime(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys := discovery(t)
	a := newAuthorization(t, true)
	email, _ := newNamedMember(t, "회원")
	t.Run("로그인으로 받은 ID 토큰의 exp - iat는 ACCESS_TOKEN_TTL이고 액세스 토큰은 그보다 1초까지 길다", func(t *testing.T) {
		want := testEnvDuration(t, "ACCESS_TOKEN_TTL")
		b := newBrowser(t)
		got := a.exchange(t, callback(t, b, redirected(t, b, a.consentLocation(t, b, email, nil))).Get("code"))
		access, id := lifetime(t, got.AccessToken, keys), lifetime(t, got.IDToken, keys)
		// Hydra는 액세스 토큰의 iat와 exp를 따로 계산해, 그 사이에 초가 바뀌면 exp - iat가 1초 길다
		require.Contains(t, []time.Duration{want, want + time.Second}, access, "액세스 토큰(ID 토큰 %v)과 ACCESS_TOKEN_TTL", id)
		require.Equal(t, want, id, "ID 토큰(액세스 토큰 %v)과 ACCESS_TOKEN_TTL", access)
	})
}
