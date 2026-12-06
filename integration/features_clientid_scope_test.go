//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestEnvoyWithFeaturesHydraClientIDMetadataScope(t *testing.T) {
	c := newMetadataClient(t, "scope.example.com", metadataCallback)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	_, keys := discovery(t)
	email, subject := newNamedMember(t, "회원")
	readWrite := func() metadataAuthorization {
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		a.scope = "mcp:read mcp:write offline_access"
		return a
	}

	t.Run("discovery 문서의 scopes_supported에 읽기, 쓰기 scope와 offline_access가 있다", func(t *testing.T) {
		resp := send(t, "GET", "/.well-known/oauth-authorization-server", http.Header{}, "")
		var doc struct {
			Scopes []string `json:"scopes_supported"`
		}
		require.NoError(t, json.Unmarshal([]byte(resp.body), &doc), "응답: %s", resp.body)
		t.Logf("scopes_supported %v", doc.Scopes)
		require.Subset(t, doc.Scopes, []string{"mcp:read", "mcp:write", "offline_access"})
	})
	t.Run("쓰기를 요청해도 켜지 않고 수락하면 액세스 토큰과 갱신한 토큰의 scp에 읽기와 offline_access만 있다", func(t *testing.T) {
		a, b := readWrite(), loggedIn(t, email)
		screen := a.consentChallenge(t, b, subject)
		described := consentAPI(t, b, "GET", layout.ConsentPath+"/request?consent_challenge="+challengeOf(t, screen), "")
		require.JSONEq(t, `{"client_id":"`+c.id+`","client_name":"","requested_access_token_audience":["`+mcpResource+`"],`+
			`"requested_scope":["mcp:read","mcp:write","offline_access"],"client_id_metadata":{"trusted":false,`+
			`"client_id_host":"scope.example.com","declared_name":"통합 테스트 앱","redirect_host":"app.example.com",`+
			`"loopback_redirect":false,"new_domain":"unknown","read_requested":true,"write_requested":true}}`, described.body)
		issued, refreshed := a.tokenScopes(t, a.decide(t, b, screen, false), keys)
		require.ElementsMatch(t, []any{"mcp:read", "offline_access"}, issued)
		require.ElementsMatch(t, []any{"mcp:read", "offline_access"}, refreshed)
	})
	t.Run("쓰기를 켜고 수락하면 액세스 토큰과 갱신한 토큰의 scp에 쓰기 scope도 있다", func(t *testing.T) {
		a, b := readWrite(), loggedIn(t, email)
		issued, refreshed := a.tokenScopes(t, a.decide(t, b, a.consentChallenge(t, b, subject), true), keys)
		require.ElementsMatch(t, []any{"mcp:read", "mcp:write", "offline_access"}, issued)
		require.ElementsMatch(t, []any{"mcp:read", "mcp:write", "offline_access"}, refreshed)
	})
	t.Run("읽기만 허용한 뒤의 쓰기 요청과 같은 읽기 요청은 다시 인가 화면으로 간다", func(t *testing.T) {
		b := loggedIn(t, email)
		first := newMetadataAuthorization(t, c.id, metadataCallback)
		first.decide(t, b, first.consentChallenge(t, b, subject), false)
		for _, a := range []metadataAuthorization{readWrite(), newMetadataAuthorization(t, c.id, metadataCallback)} {
			screen := a.consentChallenge(t, b, subject)
			require.Contains(t, screen, metadataScreen+"?consent_challenge=", "요청 scope %q", a.scope)
			t.Logf("요청 scope %q의 Hydra skip %v", a.scope, hydraRequest(t, "consent", challengeOf(t, screen))["skip"])
		}
	})
	t.Run("허용하지 않는 scope를 요청하면 Hydra가 redirect URI로 invalid_scope를 보낸다", func(t *testing.T) {
		for _, scope := range []string{"openid mcp:read", "mcp:admin", "offline mcp:read"} {
			a := newMetadataAuthorization(t, c.id, metadataCallback)
			a.scope = scope
			location := redirected(t, newBrowser(t), a.url())
			t.Logf("요청 scope %q의 응답 Location %s", scope, location)
			got := locationQuery(t, location)
			require.Equal(t, "invalid_scope", got.Get("error"), "Location %q", location)
		}
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataOffline(t *testing.T) {
	c := newMetadataClient(t, "offline.example.com", metadataCallback)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	_, keys := discovery(t)
	email, subject := newNamedMember(t, "회원")

	t.Run("offline_access 없이 읽기만 요청하면 토큰 응답에 리프레시 토큰이 없다", func(t *testing.T) {
		a, b := newMetadataAuthorization(t, c.id, metadataCallback), loggedIn(t, email)
		a.scope = "mcp:read"
		code := a.decide(t, b, a.consentChallenge(t, b, subject), false)
		resp := tokenRequest(t, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.redirectURI},
			"client_id": {a.clientID}, "code_verifier": {a.verifier}})
		require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
		var got tokens
		require.NoError(t, json.Unmarshal([]byte(resp.body), &got))
		require.Empty(t, got.RefreshToken, "토큰 응답: %s", resp.body)
		require.Equal(t, []any{"mcp:read"}, claimList(t, got.AccessToken, keys, "scp"))
	})
}
