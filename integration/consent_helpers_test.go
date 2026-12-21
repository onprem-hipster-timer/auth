//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// consentService는 테스트가 layout.ConsentPort에 띄우는 인가 서비스다. use로 CONSENT_UI_URL 값을 바꾼다. settings와 ready는
// startConsent가 읽은 URL client_id 설정과 layout.ReadyPath 핸들러다.
type consentService struct {
	handler  atomic.Pointer[http.Handler]
	settings clientconfig.Settings
	ready    http.Handler
}

func (c *consentService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	(*c.handler.Load()).ServeHTTP(w, r)
}

// use는 이후 요청을 CONSENT_UI_URL이 uiURL인 인가 서비스로 처리한다.
func (c *consentService) use(uiURL string) {
	c.useUpstreams(uiURL, consent.LocalUpstreams())
}

// useUpstreams는 이후 요청을 CONSENT_UI_URL이 uiURL이고 upstreams를 호출하는 인가 서비스로 처리한다.
func (c *consentService) useUpstreams(uiURL string, upstreams consent.Upstreams) {
	service := consent.New(uiURL, upstreams)
	service.ClientIDs = c.settings
	service.Ready = c.ready
	h := service.Handler()
	c.handler.Store(&h)
}

var consentServer = &consentService{}

// startConsent는 테스트 컨테이너의 환경 변수로 URL client_id 설정(clientconfig.FromEnv)과 layout.ReadyPath
// 핸들러(consent.ReadyFromEnv)를 읽고 CONSENT_UI_URL 없는 인가 서비스를 띄운다. 설정을 읽을 수 없으면 테스트를 멈춘다.
// 띄운 서버를 반환하고, 테스트가 끝나면 닫는다.
func startConsent(t *testing.T) *http.Server {
	t.Helper()
	settings, err := clientconfig.FromEnv()
	require.NoError(t, err, "URL client_id 설정을 읽지 못함")
	ready, err := consent.ReadyFromEnv()
	require.NoError(t, err, "상태 확인 설정을 읽지 못함")
	consentServer.settings, consentServer.ready = settings, ready
	consentServer.use("")
	return serve(t, layout.ConsentPort, consentServer)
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

// consentLocation은 b로 a의 인가 요청을 보내 identifier로 브라우저 로그인한 뒤 Hydra가 이동시키는 인가 서비스 주소다.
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

// kratosAdminDo는 Kratos 관리 API에 method path 요청을 body(비어 있지 않으면 JSON)와 함께 보내고 상태를 반환한다.
func kratosAdminDo(t *testing.T, method, path, body string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, kratosAdmin+path, strings.NewReader(body))
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}
