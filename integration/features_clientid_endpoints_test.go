//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// noCode는 Location이 code도 login_challenge도 없는 주소인지 검사하고 그 쿼리 문자열을 돌려준다.
func noCode(t *testing.T, resp reply) url.Values {
	t.Helper()
	location := resp.header.Get("Location")
	query := locationQuery(t, location)
	require.Empty(t, query.Get("code"), "Location %q", location)
	require.Empty(t, query.Get("login_challenge"), "Location %q", location)
	return query
}

func TestEnvoyWithFeaturesHydraClientIDMetadataVerifierValues(t *testing.T) {
	c := newMetadataClient(t, "verifier-values.example.com", metadataCallback)
	startHooks(t)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	email, id := newNamedMember(t, "2단계 회원")
	b := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, b, "", email, nil).status)
	secret := enrolTOTP(t, b)
	a := newMetadataAuthorization(t, c.id, metadataCallback)
	screen := a.metadataLogin(t, b, email, nil, secret)
	require.True(t, strings.HasPrefix(screen, metadataScreen+"?consent_challenge="), "Location %q", screen)
	a.tokenScopes(t, a.decide(t, b, screen, false))

	for _, verifier := range []string{"login_verifier", "consent_verifier"} {
		t.Run("Hydra가 발급하지 않은 "+verifier+"를 붙인 새 인가 요청은 로그인 요청 없이 redirect URI로 access_denied를 받는다", func(t *testing.T) {
			resp := b.do(t, "GET", newMetadataAuthorization(t, c.id, metadataCallback).url()+"&"+verifier+"=x", nil, "")
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.True(t, strings.HasPrefix(resp.header.Get("Location"), metadataCallback+"?"), "Location %q", resp.header.Get("Location"))
			require.Equal(t, "access_denied", noCode(t, resp).Get("error"))
		})
	}
	t.Run("다른 클라이언트의 로그인에서 받은 login_verifier를 붙인 새 인가 요청은 인가 요청 없이 redirect URI로 invalid_client를 받는다", func(t *testing.T) {
		other := newAuthorization(t, true)
		login := locationQuery(t, redirected(t, b, other.url())).Get("login_challenge")
		accepted := hydraAccept(t, "login", login, `{"subject":"`+id+`","remember":true}`)
		issued := locationQuery(t, accepted).Get("login_verifier")
		require.NotEmpty(t, issued, "redirect_to %q", accepted)
		resp := b.do(t, "GET", newMetadataAuthorization(t, c.id, metadataCallback).url()+"&"+url.Values{"login_verifier": {issued}}.Encode(), nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		query := noCode(t, resp)
		require.Equal(t, "invalid_client", query.Get("error"))
		require.Empty(t, query.Get("consent_challenge"))
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataOtherEndpoints(t *testing.T) {
	c := newMetadataClient(t, "other-endpoints.example.com", metadataCallback)
	startHooks(t)
	startClientIDPolicy(t, c)
	email, _ := newNamedMember(t, "회원")
	b := loggedIn(t, email)
	// 문서로 Hydra 클라이언트를 만든다
	a := newMetadataAuthorization(t, c.id, metadataCallback)
	require.NotEmpty(t, locationQuery(t, redirected(t, b, a.url())).Get("login_challenge"))

	t.Run("discovery 문서에 pushed_authorization_request_endpoint가 없다", func(t *testing.T) {
		resp := send(t, "GET", "/.well-known/openid-configuration", nil, "")
		require.Equal(t, 200, resp.status)
		require.NotContains(t, resp.body, "pushed_authorization_request_endpoint")
	})
	t.Run("본문에 client_id를 담은 POST /oauth2/par는 Envoy가 본문 없는 404로 답한다", func(t *testing.T) {
		resp := send(t, "POST", "/oauth2/par", formHeader,
			url.Values{"client_id": {c.id}, "response_type": {"code"}, "redirect_uri": {metadataCallback}}.Encode())
		require.Equal(t, 404, resp.status, "응답 %s", resp.body)
		require.Empty(t, resp.body)
	})
	t.Run("client_id 없이 request_uri만 담은 인가 요청은 로그인 요청 없이 Hydra 오류 화면으로 invalid_client를 받는다", func(t *testing.T) {
		resp := b.do(t, "GET", envoyURL+"/oauth2/auth?"+url.Values{"request_uri": {"urn:ietf:params:oauth:request_uri:x"}}.Encode(), nil, "")
		require.Equal(t, 302, resp.status, "응답 %+v", resp)
		require.Equal(t, "invalid_client", noCode(t, resp).Get("error"))
	})
	t.Run("URL client_id 클라이언트의 기기 인가 요청은 Envoy가 본문 없는 404로 답한다", func(t *testing.T) {
		resp := send(t, "POST", "/oauth2/device/auth", formHeader, url.Values{"client_id": {c.id}, "scope": {"mcp:read"}}.Encode())
		require.Equal(t, 404, resp.status, "응답 %s", resp.body)
		require.Empty(t, resp.body)
	})
	t.Run("URL client_id 클라이언트의 client_credentials 토큰 요청은 Hydra가 400 invalid_grant로 답한다", func(t *testing.T) {
		resp := send(t, "POST", "/oauth2/token", formHeader, url.Values{"grant_type": {"client_credentials"}, "client_id": {c.id}}.Encode())
		require.Equal(t, 400, resp.status, "응답 %s", resp.body)
		require.Contains(t, resp.body, `"invalid_grant"`)
	})
	t.Run("URL client_id 클라이언트의 response_type token 인가 요청은 redirect URI로 unsupported_response_type을 받는다", func(t *testing.T) {
		implicit := strings.Replace(newMetadataAuthorization(t, c.id, metadataCallback).url(), "response_type=code", "response_type=token", 1)
		resp := b.do(t, "GET", implicit, nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, "unsupported_response_type", noCode(t, resp).Get("error"))
	})
	t.Run("동적 클라이언트 등록 POST /oauth2/register는 Envoy가 본문 없는 404로 답한다", func(t *testing.T) {
		resp := send(t, "POST", "/oauth2/register", http.Header{"Content-Type": {"application/json"}}, `{"redirect_uris":["`+metadataCallback+`"]}`)
		require.Equal(t, 404, resp.status, "응답 %s", resp.body)
		require.Empty(t, resp.body)
	})
}
