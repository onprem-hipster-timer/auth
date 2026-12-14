//go:build integration

package integration

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesHydraClientIDMetadataRelogin(t *testing.T) {
	c := newMetadataClient(t, "relogin.example.com", metadataCallback)
	startHooks(t)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	email, _ := newNamedMember(t, "2단계 회원")
	b := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, b, "", email, nil).status)
	secret := enrolTOTP(t, b)
	a := newMetadataAuthorization(t, c.id, metadataCallback)
	screen := a.metadataLogin(t, b, email, nil, secret)
	require.True(t, strings.HasPrefix(screen, metadataScreen+"?consent_challenge="), "Location %q", screen)
	a.tokenScopes(t, a.decide(t, b, screen, false))

	t.Run("같은 브라우저의 다음 인가 요청은 Hydra가 기억한 로그인으로 다시 로그인하지 않고 인가 화면에 닿고 수락하면 토큰을 받는다", func(t *testing.T) {
		next := newMetadataAuthorization(t, c.id, metadataCallback)
		challenge := locationQuery(t, redirected(t, b, next.url())).Get("login_challenge")
		require.NotEmpty(t, challenge)
		require.Equal(t, true, hydraRequest(t, "login", challenge)["skip"])
		again := followEnvoy(t, b, envoyURL+"/identity/self-service/login/browser?"+url.Values{"login_challenge": {challenge}}.Encode())
		require.True(t, strings.HasPrefix(again, metadataScreen+"?consent_challenge="), "Location %q", again)
		issued, _ := next.tokenScopes(t, next.decide(t, b, again, false))
		require.Contains(t, issued, "mcp:read")
	})
	t.Run("클라이언트가 prompt=login을 보낸 인가 요청의 로그인 요청은 skip이 아니다", func(t *testing.T) {
		next := newMetadataAuthorization(t, c.id, metadataCallback)
		challenge := locationQuery(t, redirected(t, b, next.url()+"&prompt=login")).Get("login_challenge")
		require.NotEmpty(t, challenge)
		request := hydraRequest(t, "login", challenge)
		require.Equal(t, false, request["skip"])
		requestURL, _ := request["request_url"].(string)
		require.Equal(t, "login", locationQuery(t, requestURL).Get("prompt"), "request_url %q", requestURL)
	})
	t.Run("prompt를 보내지 않은 인가 요청은 prompt 없이 Hydra로 간다", func(t *testing.T) {
		next := newMetadataAuthorization(t, c.id, metadataCallback)
		challenge := locationQuery(t, redirected(t, b, next.url())).Get("login_challenge")
		requestURL, _ := hydraRequest(t, "login", challenge)["request_url"].(string)
		require.False(t, locationQuery(t, requestURL).Has("prompt"), "request_url %q", requestURL)
	})
}
