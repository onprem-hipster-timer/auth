//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesHydraClientIDMetadataResource(t *testing.T) {
	c := newMetadataClient(t, "resource.example.com", metadataCallback)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	email, subject := newNamedMember(t, "회원")

	t.Run("resource를 보내고 수락하면 액세스 토큰과 갱신한 토큰의 aud에 그 resource가 있다", func(t *testing.T) {
		a, b := newMetadataAuthorization(t, c.id, metadataCallback), loggedIn(t, email)
		issued, refreshed := a.tokenClaim(t, a.decide(t, b, a.consentChallenge(t, b, subject), false), "aud")
		require.Contains(t, issued, mcpResource)
		require.Contains(t, refreshed, mcpResource)
	})
	t.Run("수락한 액세스 토큰과 갱신한 토큰에는 schema_id가 있고 이메일 주소와 이름이 없다", func(t *testing.T) {
		a, b := newMetadataAuthorization(t, c.id, metadataCallback), loggedIn(t, email)
		issued, refreshed := a.tokenClaims(t, a.decide(t, b, a.consentChallenge(t, b, subject), false))
		for _, claims := range []map[string]any{issued, refreshed} {
			require.Equal(t, "default", claims["schema_id"], "클레임 %v", claims)
			for _, name := range []string{"email", "email_verified", "name"} {
				require.NotContains(t, claims, name, "클레임 %v", claims)
			}
		}
	})
	for name, resources := range map[string][]string{
		"목록에 없는 resource를":             {"https://other.example.com/mcp"},
		"목록에 있는 값과 끝의 /만 다른 resource를": {mcpResource + "/"},
		"resource 없이":                  nil,
	} {
		t.Run(name+" 보낸 인가 요청은 인가 화면 없이 redirect URI로 invalid_target을 받는다", func(t *testing.T) {
			a, b := newMetadataAuthorization(t, c.id, metadataCallback), loggedIn(t, email)
			a.resources = resources
			login := locationQuery(t, redirected(t, b, a.url())).Get("login_challenge")
			require.NotEmpty(t, login)
			consent := redirected(t, b, hydraAccept(t, "login", login, `{"subject":"`+subject+`"}`))
			final := redirected(t, b, redirected(t, b, consent))
			got := locationQuery(t, final)
			require.Equal(t, "invalid_target", got.Get("error"), "Location %q", final)
		})
	}
}
