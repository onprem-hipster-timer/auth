//go:build integration

package integration

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestEnvoyWithFeaturesHydraClientIDMetadataOfflineName(t *testing.T) {
	c := newMetadataClient(t, "offline-name.example.com", metadataCallback)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	email, subject := newNamedMember(t, "회원")
	a, b := newMetadataAuthorization(t, c.id, metadataCallback), loggedIn(t, email)
	a.scope = "mcp:read offline"
	screen := a.consentChallenge(t, b, subject)

	t.Run("offline을 요청한 인가 요청은 requested_scope에 offline_access로 적는다", func(t *testing.T) {
		described := consentAPI(t, b, "GET", layout.ConsentPath+"/request?consent_challenge="+challengeOf(t, screen), "")
		require.Equal(t, 200, described.status, "응답: %s", described.body)
		var got struct {
			Scope []string `json:"requested_scope"`
		}
		require.NoError(t, json.Unmarshal([]byte(described.body), &got), "응답: %s", described.body)
		require.Equal(t, []string{"mcp:read", "offline_access"}, got.Scope)
	})
	t.Run("수락하면 리프레시 토큰을 받아 갱신할 수 있고 두 액세스 토큰의 scp에는 요청한 이름 offline이 있다", func(t *testing.T) {
		issued, refreshed := a.tokenScopes(t, a.decide(t, b, screen, false))
		require.ElementsMatch(t, []any{"mcp:read", "offline"}, issued)
		require.ElementsMatch(t, []any{"mcp:read", "offline"}, refreshed)
	})
	t.Run("수락한 뒤 승인 목록은 granted_scope에 offline_access로 적는다", func(t *testing.T) {
		list := approvalsOf(t, b).Approvals
		require.Len(t, list, 1)
		require.Equal(t, []string{"mcp:read", "offline_access"}, list[0].GrantedScope)
	})
}
