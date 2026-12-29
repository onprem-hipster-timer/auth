//go:build integration

package integration

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent"
)

func TestEnvoyWithFeaturesHydraClientIDMetadataSecondFactorExempt(t *testing.T) {
	c := newMetadataClient(t, "second-factor-exempt.example.com", metadataCallback)
	startHooks(t)
	startClientIDPolicy(t, c)
	exemptEmail, exemptID := newNamedMember(t, "목록에 있는 회원")
	email, _ := newNamedMember(t, "목록에 없는 회원")
	t.Setenv("SECOND_FACTOR_EXEMPT_IDENTITIES", exemptID)
	exempt, err := consent.SecondFactorExemptFromEnv()
	require.NoError(t, err)
	consentServer.exempt = exempt
	consentServer.use(metadataScreen)
	t.Cleanup(func() {
		consentServer.exempt = nil
		consentServer.use("")
	})

	t.Run("SECOND_FACTOR_EXEMPT_IDENTITIES에 있는 회원은 2단계 인증 없이 인가 화면에서 수락하고 토큰을 받는다", func(t *testing.T) {
		b := newBrowser(t)
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		screen := a.metadataLogin(t, b, exemptEmail, nil, "")
		require.True(t, strings.HasPrefix(screen, metadataScreen+"?consent_challenge="), "Location %q", screen)
		require.Equal(t, 200, describeStatus(t, b, screen).status)
		issued, _ := a.tokenScopes(t, a.decide(t, b, screen, false))
		require.Contains(t, issued, "mcp:read")
	})
	t.Run("SECOND_FACTOR_EXEMPT_IDENTITIES에 없는 회원은 2단계 인증 없이 읽거나 수락하면 second_factor_required를 받는다", func(t *testing.T) {
		b := newBrowser(t)
		screen := newMetadataAuthorization(t, c.id, metadataCallback).metadataLogin(t, b, email, nil, "")
		require.True(t, strings.HasPrefix(screen, metadataScreen+"?consent_challenge="), "Location %q", screen)
		for _, resp := range []reply{describeStatus(t, b, screen), acceptStatus(t, b, screen)} {
			require.Equal(t, 403, resp.status, "응답 %+v", resp)
			require.Contains(t, resp.body, `"second_factor_required"`)
		}
	})
}
