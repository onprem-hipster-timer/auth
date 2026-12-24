//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// metadataBye는 startURLLogin의 클라이언트 문서에 있는 로그아웃 후 주소다.
var metadataBye = strings.TrimSuffix(metadataCallback, "/callback") + "/bye"

// logoutScreen은 b로 id_token_hint가 idToken인 로그아웃을 시작했을 때 인가 서비스가 이동시키는 인가 화면 주소의 logout_challenge다.
// extra는 로그아웃 요청에 더할 쿼리 매개변수의 이름, 값 쌍이다.
func logoutScreen(t *testing.T, b *browser, idToken string, extra ...string) string {
	t.Helper()
	screen := redirected(t, b, logoutAtConsent(t, b, idToken, extra...))
	require.True(t, strings.HasPrefix(screen, metadataScreen+"?logout_challenge="), "Location %q", screen)
	return locationQuery(t, screen).Get("logout_challenge")
}

// logoutAtConsent는 b로 id_token_hint가 idToken인 로그아웃을 시작했을 때 Hydra가 이동시키는 인가 서비스 주소다.
// extra는 logoutScreen과 같다.
func logoutAtConsent(t *testing.T, b *browser, idToken string, extra ...string) string {
	t.Helper()
	q := url.Values{"id_token_hint": {idToken}}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	address := redirected(t, b, envoyURL+"/oauth2/sessions/logout?"+q.Encode())
	require.True(t, strings.HasPrefix(address, envoyURL+layout.LogoutPath+"?logout_challenge="), "Location %q", address)
	return address
}

// decideLogout은 b의 세션으로 challenge의 로그아웃 요청을 accept로 결정한 응답이다.
func decideLogout(t *testing.T, b *browser, challenge string, accept bool) reply {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"logout_challenge": challenge, "accept": accept})
	return consentAPI(t, b, "POST", layout.LogoutPath, string(body))
}

// urlLogin은 로그아웃할 URL client_id 클라이언트 c와, 그 클라이언트로 로그인해 idToken을 받은 브라우저 b다.
type urlLogin struct {
	c       *metadataClient
	b       *browser
	idToken string
}

// startURLLogin은 host의 클라이언트로 policy 서비스를 띄우고, 새 회원이 2단계 인증을 거쳐 openid mcp:read를 허용한 urlLogin이다.
func startURLLogin(t *testing.T, host string) urlLogin {
	t.Helper()
	c := newMetadataClient(t, host, metadataCallback)
	c.extra = `,"post_logout_redirect_uris":["` + metadataBye + `"]`
	startHooks(t)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	email, _ := newNamedMember(t, "로그아웃 회원")
	b := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, b, "", email, nil).status)
	secret := enrolTOTP(t, b)
	a := newMetadataAuthorization(t, c.id, metadataCallback)
	a.scope = "openid mcp:read"
	resp := tokenRequest(t, a.tokenForm(a.decide(t, b, a.metadataLogin(t, b, email, nil, secret), false)))
	require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
	var got tokens
	require.NoError(t, json.Unmarshal([]byte(resp.body), &got))
	require.NotEmpty(t, got.IDToken, "토큰 응답: %s", resp.body)
	return urlLogin{c: c, b: b, idToken: got.IDToken}
}

// remembered는 l의 브라우저가 보낸 새 인가 요청에서 Hydra가 로그인 세션을 기억하는지(로그인 요청의 skip)다.
func (l urlLogin) remembered(t *testing.T) any {
	t.Helper()
	next := newMetadataAuthorization(t, l.c.id, metadataCallback)
	login := locationQuery(t, redirected(t, l.b, next.url())).Get("login_challenge")
	require.NotEmpty(t, login)
	return hydraRequest(t, "login", login)["skip"]
}

func TestEnvoyWithFeaturesHydraClientIDMetadataIDToken(t *testing.T) {
	l := startURLLogin(t, "id-token.example.com")

	t.Run("ID 토큰의 계정 클레임은 schema_id뿐이다", func(t *testing.T) {
		_, keys := discovery(t)
		var claims map[string]any
		require.NoError(t, verifyRS256(l.idToken, keys, &claims))
		require.Equal(t, "default", claims["schema_id"])
		for _, name := range []string{"email", "email_verified", "name"} {
			require.NotContains(t, claims, name)
		}
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataLogout(t *testing.T) {
	l := startURLLogin(t, "logout.example.com")

	t.Run("인가 화면이 없으면 로그아웃은 403으로 거부되고 로그인은 남는다", func(t *testing.T) {
		consentServer.use("")
		defer consentServer.use(metadataScreen)
		refused := l.b.do(t, "GET", logoutAtConsent(t, l.b, l.idToken), nil, "")
		require.Equal(t, 403, refused.status, "응답 %s", refused.body)
		require.Contains(t, refused.body, "logout_not_allowed")
		require.Equal(t, true, l.remembered(t))
		require.Equal(t, 200, l.b.whoami(t))
	})
	t.Run("인가 화면은 로그아웃을 요청한 클라이언트를 읽고 사용자가 거부하면 로그인은 남는다", func(t *testing.T) {
		challenge := logoutScreen(t, l.b, l.idToken)
		described := consentAPI(t, l.b, "GET", layout.LogoutPath+"/request?logout_challenge="+challenge, "")
		require.Equal(t, 200, described.status, "응답 %s", described.body)
		require.JSONEq(t, `{"client_id":"`+l.c.id+`","client_name":"","client_id_metadata":{"trusted":false,`+
			`"client_id_host":"logout.example.com","declared_name":"통합 테스트 앱"}}`, described.body)
		declined := decideLogout(t, l.b, challenge, false)
		require.Equal(t, 204, declined.status, "응답 %s", declined.body)
		require.Empty(t, declined.body)
		require.Equal(t, true, l.remembered(t))
		require.Equal(t, 200, l.b.whoami(t))
	})
	t.Run("세션이 없거나 다른 회원의 세션이면 로그아웃 요청을 읽거나 결정할 수 없다", func(t *testing.T) {
		challenge := logoutScreen(t, l.b, l.idToken)
		other, _ := newNamedMember(t, "다른 회원")
		for _, session := range []*browser{nil, loggedIn(t, other)} {
			for _, refused := range []reply{
				consentAPI(t, session, "GET", layout.LogoutPath+"/request?logout_challenge="+challenge, ""),
				decideLogout(t, session, challenge, true),
				decideLogout(t, session, challenge, false),
			} {
				require.Equal(t, 403, refused.status, "응답 %s", refused.body)
				require.Contains(t, refused.body, "consent_forbidden")
			}
		}
	})
	t.Run("사용자가 허용하고 redirect_to로 가면 Hydra와 Kratos의 로그인이 모두 끝나고 브라우저는 문서의 로그아웃 후 주소로 돌아간다", func(t *testing.T) {
		accepted := decideLogout(t, l.b, logoutScreen(t, l.b, l.idToken,
			"post_logout_redirect_uri", metadataBye, "state", "bye-state"), true)
		require.Equal(t, 200, accepted.status, "응답 %s", accepted.body)
		var out struct {
			RedirectTo string `json:"redirect_to"`
		}
		require.NoError(t, json.Unmarshal([]byte(accepted.body), &out))
		require.Equal(t, metadataBye+"?state=bye-state", redirected(t, l.b, out.RedirectTo))
		waitKratosSignedOut(t, l.b)
		require.Equal(t, false, l.remembered(t))
	})
}

// registeredLogoutURIs는 Hydra 관리 API로 읽은 id의 클라이언트의 로그아웃 후 주소다. 클라이언트가 없으면 ok가 false다.
func registeredLogoutURIs(t *testing.T, id string) (uris []string, ok bool) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", hydraClients+"/"+url.PathEscape(id), nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == 404 {
		return nil, false
	}
	require.Equal(t, 200, resp.StatusCode)
	var registered struct {
		URIs []string `json:"post_logout_redirect_uris"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&registered))
	return registered.URIs, true
}

// authorizeWithLogoutURI는 https와 루프백 redirect URI, 로그아웃 후 주소 uri를 담은 문서를 host에 두고 보낸 인가 요청의 응답과 그
// client_id다.
func authorizeWithLogoutURI(t *testing.T, host, uri string) (resp reply, id string) {
	t.Helper()
	c := newMetadataClient(t, host, metadataCallback, "http://localhost:3118/callback")
	c.extra = `,"post_logout_redirect_uris":["` + metadataBye + `","` + uri + `"]`
	startClientIDPolicy(t, c)
	return newBrowser(t).do(t, "GET", newMetadataAuthorization(t, c.id, metadataCallback).url(), nil, ""), c.id
}

func TestEnvoyWithFeaturesHydraClientIDMetadataLogoutAddresses(t *testing.T) {
	for _, c := range []struct{ name, host, uri string }{
		{"redirect URI와 호스트가 다르면", "logout-host.example.com", "https://other.example.com/bye"},
		{"redirect URI와 포트가 다르면", "logout-port.example.com", "https://app.example.com:8443/bye"},
		{"localhost 표기의 루프백 주소이면", "logout-localhost.example.com", "http://localhost:3118/bye"},
	} {
		t.Run("문서의 로그아웃 후 주소가 "+c.name+" 인가 요청은 400 invalid_client로 답하고 Hydra에 클라이언트를 만들지 않는다", func(t *testing.T) {
			resp, id := authorizeWithLogoutURI(t, c.host, c.uri)
			require.Equal(t, 400, resp.status, "응답: %s", resp.body)
			require.Equal(t, clientIDRefused(400), resp.body)
			require.Empty(t, resp.header.Get("Location"))
			_, ok := registeredLogoutURIs(t, id)
			require.False(t, ok)
		})
	}
	for _, c := range []struct{ name, host, uri string }{
		{"루프백 redirect URI가 있는 문서의 포트 없는 127.0.0.1 주소", "logout-loopback.example.com", "http://127.0.0.1/bye"},
		{"redirect URI와 호스트가 같고 프래그먼트가 있는 주소", "logout-fragment.example.com", "https://app.example.com/bye#done"},
		{"redirect URI와 호스트가 같고 사용자 정보가 있는 주소", "logout-userinfo.example.com", "https://user@app.example.com/bye"},
	} {
		t.Run(c.name+"는 로그아웃 후 주소로 Hydra에 등록되고 인가 요청은 로그인으로 이어진다", func(t *testing.T) {
			resp, id := authorizeWithLogoutURI(t, c.host, c.uri)
			require.Contains(t, resp.header.Get("Location"), "login_challenge=", "응답: %+v", resp)
			uris, ok := registeredLogoutURIs(t, id)
			require.True(t, ok)
			require.Equal(t, []string{metadataBye, c.uri}, uris)
		})
	}
}
