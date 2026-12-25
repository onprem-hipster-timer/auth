//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// registeredClient는 Hydra 관리 API로 읽은 id의 클라이언트의 redirect URI와 로그아웃 후 주소다. 클라이언트가 없으면 ok가 false다.
func registeredClient(t *testing.T, id string) (redirects, logouts []string, ok bool) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", hydraClients+"/"+url.PathEscape(id), nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == 404 {
		return nil, nil, false
	}
	require.Equal(t, 200, resp.StatusCode)
	var registered struct {
		Redirects []string `json:"redirect_uris"`
		Logouts   []string `json:"post_logout_redirect_uris"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&registered))
	return registered.Redirects, registered.Logouts, true
}

func TestEnvoyWithFeaturesHydraClientIDMetadataLoopback(t *testing.T) {
	documented := []string{"http://127.0.0.1:49152/callback", "http://[::1]:49152/callback", "http://127.0.0.1/no-port",
		"http://localhost:3118/callback", "http://localhost:3119/callback", "http://127.0.0.1:49153/callback"}
	c := newMetadataClient(t, "loopback.example.com", documented...)
	startClientIDPolicy(t, c)
	_, subject := newNamedMember(t, "회원")

	for name, redirectURI := range map[string]string{
		"문서와 포트가 다른 127.0.0.1 주소":          "http://127.0.0.1:50001/callback",
		"문서와 포트가 다른 [::1] 주소":              "http://[::1]:50001/callback",
		"문서에 포트 없이 적고 포트를 붙인 127.0.0.1 주소": "http://127.0.0.1:50001/no-port",
		"문서와 포트까지 같은 localhost 주소":         "http://localhost:3118/callback",
	} {
		t.Run(name+"로 인가를 요청하면 그 주소로 인가 코드가 돌아오고 같은 주소로 토큰을 받는다", func(t *testing.T) {
			a := newMetadataAuthorization(t, c.id, redirectURI)
			a.exchangeAndRefresh(t, codeOf(t, a.location(t, newBrowser(t), subject), redirectURI))
		})
		t.Run(name+"의 form_post 인가 요청은 그 주소로 보내는 폼으로 응답한다", func(t *testing.T) {
			a := newMetadataAuthorization(t, c.id, redirectURI)
			resp := authorizationReply(t, newBrowser(t), a.url()+"&response_mode=form_post", subject)
			require.Equal(t, 200, resp.status, "인가 응답 %s", resp.body)
			require.Contains(t, resp.body, `action="`+redirectURI+`"`)
			require.Contains(t, resp.body, `name="code"`)
			require.Contains(t, resp.body, `name="iss"`)
		})
	}
	t.Run("문서에 적은 포트와 다른 localhost 주소의 인가 요청은 Hydra가 오류 화면으로 보낸다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, "http://localhost:50001/callback")
		resp := newBrowser(t).do(t, "GET", a.url(), nil, "")
		requireHydraError(t, resp, "redirect_uri")
	})
	for name, redirectURI := range map[string]string{
		"문서에 127.0.0.1로만 적은 경로를 [::1]로 적은 주소":     "http://[::1]:50001/no-port",
		"문서에 127.0.0.1로만 적은 경로를 localhost로 적은 주소": "http://localhost:50001/no-port",
		"문서에 없는 호스트 127.0.0.2의 주소":                "http://127.0.0.2:50001/callback",
		"문서와 경로가 다른 127.0.0.1 주소":                 "http://127.0.0.1:50001/other",
	} {
		t.Run(name+"의 인가 요청은 Hydra가 오류 화면으로 보낸다", func(t *testing.T) {
			a := newMetadataAuthorization(t, c.id, redirectURI)
			requireHydraError(t, newBrowser(t).do(t, "GET", a.url(), nil, ""), "redirect_uri")
		})
	}
	t.Run("인가 요청과 포트가 다른 redirect_uri로 보낸 토큰 요청은 400 invalid_grant로 답한다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, "http://127.0.0.1:50001/callback")
		form := a.tokenForm(codeOf(t, a.location(t, newBrowser(t), subject), a.redirectURI))
		form.Set("redirect_uri", "http://127.0.0.1:50002/callback")
		resp := tokenRequest(t, form)
		require.Equal(t, 400, resp.status, "토큰 응답: %s", resp.body)
		require.Contains(t, resp.body, `"invalid_grant"`)
	})
	t.Run("문서의 redirect URI는 포트와 호스트를 적은 그대로 Hydra에 등록된다", func(t *testing.T) {
		require.Contains(t, redirected(t, newBrowser(t), newMetadataAuthorization(t, c.id, documented[0]).url()), "login_challenge=")
		registered, _, ok := registeredClient(t, c.id)
		require.True(t, ok)
		require.Equal(t, documented, registered)
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataLoopbackLogout(t *testing.T) {
	const bye = "http://127.0.0.1:49152/logout"
	c := newMetadataClient(t, "loopback-logout.example.com", "http://127.0.0.1:49152/callback")
	c.extra = `,"post_logout_redirect_uris":["` + bye + `"]`
	startClientIDPolicy(t, c)
	_, subject := newNamedMember(t, "회원")
	b := newBrowser(t)
	a := newMetadataAuthorization(t, c.id, "http://127.0.0.1:50001/callback")
	a.scope = "openid mcp:read"
	login := locationQuery(t, redirected(t, b, a.url())).Get("login_challenge")
	accepted := hydraAccept(t, "login", login, `{"subject":"`+subject+`","remember":true}`)
	consent := locationQuery(t, redirected(t, b, accepted)).Get("consent_challenge")
	final := redirected(t, b, hydraAccept(t, "consent", consent, `{"grant_scope":["openid","mcp:read"]}`))
	resp := tokenRequest(t, a.tokenForm(codeOf(t, final, a.redirectURI)))
	require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
	var got tokens
	require.NoError(t, json.Unmarshal([]byte(resp.body), &got))

	t.Run("문서와 포트가 다른 로그아웃 후 주소의 로그아웃 요청은 Hydra가 오류 화면으로 보낸다", func(t *testing.T) {
		q := url.Values{"id_token_hint": {got.IDToken}, "post_logout_redirect_uri": {"http://127.0.0.1:50001/logout"}}
		resp := b.do(t, "GET", envoyURL+"/oauth2/sessions/logout?"+q.Encode(), nil, "")
		requireHydraError(t, resp, "post_logout_redirect_uri")
	})
	t.Run("문서의 루프백 로그아웃 후 주소로 로그아웃을 요청하고 수락하면 브라우저가 그 주소로 돌아간다", func(t *testing.T) {
		challenge := locationQuery(t, logoutAtConsent(t, b, got.IDToken, "post_logout_redirect_uri", bye)).Get("logout_challenge")
		require.Equal(t, bye, redirected(t, b, hydraAccept(t, "logout", challenge, "")))
	})
}
