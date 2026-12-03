//go:build integration

package integration

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// hookTokenClaims는 훅 요청 토큰에서 애플리케이션이 확인하는 클레임이다.
type hookTokenClaims struct {
	Iss      string   `json:"iss"`
	Aud      []string `json:"aud"`
	Sub      string   `json:"sub"`
	ClientID string   `json:"client_id"`
	Exp      int64    `json:"exp"`
	Iat      int64    `json:"iat"`
	Nbf      int64    `json:"nbf"`
	Jti      string   `json:"jti"`
	Scp      []string `json:"scp"`
}

// requireHookToken은 훅 요청의 Authorization 값이 Bearer JWT이고, 애플리케이션이 하듯 auth의 discovery 문서가 가리키는 JWKS로
// 서명을 확인할 수 있으며, iss가 AUTH_PUBLIC_URL 뒤에 /, aud가 KRATOS_HOOK_AUDIENCE, sub가 KRATOS_HOOK_CLIENT_ID이고 받은 시각에
// 만료되지 않은 토큰인지 확인하고 클레임을 돌려준다.
func requireHookToken(t *testing.T, call hookCall) hookTokenClaims {
	t.Helper()
	token, ok := strings.CutPrefix(call.key, "Bearer ")
	require.True(t, ok, "Authorization이 Bearer가 아님: %q", call.key)
	issuer, keys := discovery(t)
	var c hookTokenClaims
	require.NoError(t, verifyRS256(token, keys, &c), "JWKS로 서명을 확인할 수 없음")
	require.Equal(t, testEnvValue(t, "AUTH_PUBLIC_URL")+"/", c.Iss, "iss")
	require.Equal(t, issuer, c.Iss, "discovery의 issuer")
	require.Equal(t, []string{envvar.KratosHookAudience.Value()}, c.Aud, "aud")
	require.Equal(t, envvar.KratosHookClientID.Value(), c.Sub, "sub")
	require.Equal(t, envvar.KratosHookClientID.Value(), c.ClientID, "client_id")
	require.Greater(t, c.Exp, call.at.Unix(), "받은 시각에 만료된 토큰")
	return c
}

// testEnvValue는 test.env의 name 값이다.
func testEnvValue(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("test.env")
	require.NoError(t, err)
	for line := range strings.Lines(string(data)) {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), name+"="); ok {
			return value
		}
	}
	require.Failf(t, "test.env에 값이 없음", "%s", name)
	return ""
}
