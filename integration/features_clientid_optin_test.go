//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// optInScope는 features.env의 CLIENT_ID_METADATA_OPT_IN_SCOPES다.
const optInScope = "mcp:share"

func TestEnvoyWithFeaturesHydraClientIDMetadataOptIn(t *testing.T) {
	c := newMetadataClient(t, "opt-in.example.com", metadataCallback)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	email, subject := newNamedMember(t, "회원")
	readShare := func() metadataAuthorization {
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		a.scope = "mcp:read " + optInScope + " offline_access"
		return a
	}

	t.Run("discovery 문서의 scopes_supported에 선택 scope가 있다", func(t *testing.T) {
		resp := send(t, "GET", "/.well-known/oauth-authorization-server", http.Header{}, "")
		var doc struct {
			Scopes []string `json:"scopes_supported"`
		}
		require.NoError(t, json.Unmarshal([]byte(resp.body), &doc), "응답: %s", resp.body)
		require.Contains(t, doc.Scopes, optInScope)
	})
	t.Run("선택 scope를 요청해도 켜지 않고 수락하면 액세스 토큰과 갱신한 토큰의 scp에 선택 scope가 없다", func(t *testing.T) {
		a, b := readShare(), loggedIn(t, email)
		screen := a.consentChallenge(t, b, subject)
		described := consentAPI(t, b, "GET", layout.ConsentPath+"/request?consent_challenge="+challengeOf(t, screen), "")
		var got struct {
			Metadata struct {
				OptInRequested []string `json:"opt_in_requested"`
			} `json:"client_id_metadata"`
		}
		require.NoError(t, json.Unmarshal([]byte(described.body), &got), "응답: %s", described.body)
		require.Equal(t, []string{optInScope}, got.Metadata.OptInRequested)
		issued, refreshed := a.tokenScopes(t, a.decide(t, b, screen, false))
		require.ElementsMatch(t, []any{"mcp:read", "offline_access"}, issued)
		require.ElementsMatch(t, []any{"mcp:read", "offline_access"}, refreshed)
	})
	t.Run("선택 scope를 켜고 수락하면 액세스 토큰과 갱신한 토큰의 scp에 선택 scope가 있다", func(t *testing.T) {
		a, b := readShare(), loggedIn(t, email)
		code := a.decideOptIn(t, b, a.consentChallenge(t, b, subject), false, []string{optInScope})
		issued, refreshed := a.tokenScopes(t, code)
		require.ElementsMatch(t, []any{"mcp:read", optInScope, "offline_access"}, issued)
		require.ElementsMatch(t, []any{"mcp:read", optInScope, "offline_access"}, refreshed)
	})
	t.Run("선택 scope를 켜지 않고 허용한 뒤 같은 요청은 다시 인가 화면으로 간다", func(t *testing.T) {
		b := loggedIn(t, email)
		first := readShare()
		first.decide(t, b, first.consentChallenge(t, b, subject), false)
		screen := readShare().consentChallenge(t, b, subject)
		require.Contains(t, screen, metadataScreen+"?consent_challenge=")
	})
}
