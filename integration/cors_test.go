//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithPolicyCORSDisabled(t *testing.T) {
	env := startPolicy(t)

	t.Run("CORS_ALLOWED_ORIGINS가 없으면 사전 요청은 Hydra로 전달하고 응답에 CORS 헤더가 없다", func(t *testing.T) {
		resp := preflight(t, "/oauth2/token", "https://app.example.com")
		got := env.hydra.take()
		require.Equal(t, 200, resp.status, "Hydra가 받은 요청 %+v", got)
		require.Len(t, got, 1)
		require.Equal(t, "OPTIONS", got[0].method, "Hydra가 받은 요청 %+v", got)
		assertNoCORS(t, resp)
	})

	t.Run("CORS_ALLOWED_ORIGINS가 없으면 Origin이 있는 Kratos 요청의 응답에도 CORS 헤더가 없다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/sessions/whoami", http.Header{"Origin": {"https://app.example.com"}}, "")
		env.kratos.take()
		require.Equal(t, 200, resp.status)
		assertNoCORS(t, resp)
	})
}
