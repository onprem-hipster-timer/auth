//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestEnvoyWithHydraConsentSkip(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys := discovery(t)
	a := newAuthorization(t, true)

	email, memberID := newNamedMember(t, "회원")
	t.Run("skip_consent 클라이언트의 회원 로그인은 인가 화면 없이 코드를 받고, 액세스 토큰과 ID 토큰에 회원 클레임이, 리프레시 토큰이 담긴다", func(t *testing.T) {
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

// consentAPI는 b(nil이면 쿠키 없이)로 인가 서비스의 path에 요청한다.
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
	t.Run("인가 화면이 필요한 클라이언트의 인가 서비스 주소는 CONSENT_UI_URL에 consent_challenge를 붙인 주소로 이동한다", func(t *testing.T) {
		location := redirected(t, b, a.consentLocation(t, b, email, nil))
		challenge = challengeOf(t, location)
		require.Equal(t, screen+"?consent_challenge="+url.QueryEscape(challenge), location, "Location")
	})

	request := layout.ConsentPath + "/request?" + url.Values{"consent_challenge": {challenge}}.Encode()
	t.Run("인가 요청 조회는 로그인한 회원의 세션에는 클라이언트와 요청한 scope, audience를 반환하고 다른 회원의 세션이나 세션 없는 요청에는 403이다", func(t *testing.T) {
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
		t.Logf("조회 %d %s, 수락 %d %s, 인가 서비스 주소 %d %s", get.status, get.body, post.status, post.body, page.status, page.body)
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

	t.Run("CONSENT_UI_URL이 없으면 인가 화면이 필요한 클라이언트는 access_denied를 받는다", func(t *testing.T) {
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

	t.Run("로그인 뒤 인가 서비스 주소로 가기 전에 identity를 비활성으로 바꾸면 skip_consent 클라이언트는 코드 없이 access_denied를 받는다", func(t *testing.T) {
		email, id := newNamedMember(t, "회원")
		b := newBrowser(t)
		location := a.consentLocation(t, b, email, nil)
		setState(t, id, "inactive")
		got := callback(t, b, redirected(t, b, location))
		require.Equal(t, "access_denied", got.Get("error"), "클라이언트가 받은 쿼리 %v", got)
		require.Empty(t, got.Get("code"), "클라이언트가 받은 쿼리 %v", got)
	})

	t.Run("로그인 뒤 인가 서비스 주소로 가기 전에 identity를 삭제하면 skip_consent 클라이언트는 코드 없이 access_denied를 받는다", func(t *testing.T) {
		email, id := newNamedMember(t, "회원")
		b := newBrowser(t)
		location := a.consentLocation(t, b, email, nil)
		require.Equal(t, 204, kratosAdminDo(t, "DELETE", "/admin/identities/"+id, ""), "삭제 응답")
		got := callback(t, b, redirected(t, b, location))
		require.Equal(t, "access_denied", got.Get("error"), "클라이언트가 받은 쿼리 %v", got)
		require.Empty(t, got.Get("code"), "클라이언트가 받은 쿼리 %v", got)
	})

	t.Run("인가 화면에서 수락하기 전에 identity를 비활성으로 바꾸면 Kratos가 그 세션을 인정하지 않아 수락은 403 consent_forbidden이다", func(t *testing.T) {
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
