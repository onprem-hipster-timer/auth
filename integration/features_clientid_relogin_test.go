//go:build integration

package integration

import (
	"encoding/json"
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

	t.Run("Hydra가 로그인을 기억한 브라우저에서 다른 클라이언트의 로그인 요청은 skip이다", func(t *testing.T) {
		_, challenge := newAuthorization(t, true).loginChallenge(t, b)
		require.Equal(t, true, hydraRequest(t, "login", challenge)["skip"])
	})
	t.Run("같은 브라우저의 URL client_id 클라이언트 로그인 요청은 skip이 아니고 prompt에 login이 있다", func(t *testing.T) {
		next := newMetadataAuthorization(t, c.id, metadataCallback)
		challenge := locationQuery(t, redirected(t, b, next.url())).Get("login_challenge")
		require.NotEmpty(t, challenge)
		request := hydraRequest(t, "login", challenge)
		require.Equal(t, false, request["skip"])
		requestURL, _ := request["request_url"].(string)
		require.Equal(t, "login", locationQuery(t, requestURL).Get("prompt"), "request_url %q", requestURL)
	})
	t.Run("prompt에 consent를 담은 요청도 login을 더해 로그인 요청이 skip이 아니다", func(t *testing.T) {
		next := newMetadataAuthorization(t, c.id, metadataCallback)
		challenge := locationQuery(t, redirected(t, b, next.url()+"&prompt=consent")).Get("login_challenge")
		require.NotEmpty(t, challenge)
		request := hydraRequest(t, "login", challenge)
		require.Equal(t, false, request["skip"])
		requestURL, _ := request["request_url"].(string)
		require.Equal(t, "consent login", locationQuery(t, requestURL).Get("prompt"), "request_url %q", requestURL)
	})
	t.Run("prompt가 none인 요청은 로그인 화면 없이 redirect URI로 login_required를 받는다", func(t *testing.T) {
		next := newMetadataAuthorization(t, c.id, metadataCallback)
		final := redirected(t, b, next.url()+"&"+url.Values{"prompt": {"none"}}.Encode())
		require.True(t, strings.HasPrefix(final, metadataCallback+"?"), "Location %q", final)
		require.Equal(t, "login_required", locationQuery(t, final).Get("error"), "Location %q", final)
	})
	t.Run("Kratos 세션이 있는 브라우저도 이 로그인 요청으로 만든 로그인 플로우는 다시 인증을 받는 플로우다", func(t *testing.T) {
		next := newMetadataAuthorization(t, c.id, metadataCallback)
		challenge := locationQuery(t, redirected(t, b, next.url())).Get("login_challenge")
		flow := newBrowserFlow(t, b, "login", url.Values{"login_challenge": {challenge}}.Encode())
		var body struct {
			Refresh bool `json:"refresh"`
		}
		require.NoError(t, json.Unmarshal([]byte(flow.raw.body), &body), "응답: %s", flow.raw.body)
		require.True(t, body.Refresh, "응답: %s", flow.raw.body)
	})
}
