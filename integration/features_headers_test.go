//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesPolicyForwardHeaders(t *testing.T) {
	env := startPolicy(t)

	t.Run("KRATOS_FORWARD_HEADERS에 지정한 True-Client-Ip만 Kratos로 전달하고 나머지 클라이언트 주소 헤더는 제거한다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/sessions/whoami", http.Header{
			"X-Forwarded-For":  {"203.0.113.9"},
			"True-Client-Ip":   {"203.0.113.10"},
			"X-Real-Ip":        {"203.0.113.11"},
			"Cf-Connecting-Ip": {"203.0.113.12"},
			"Cf-Ipcity":        {"c"},
			"Cf-Ipcountry":     {"k"},
		}, "")
		got := env.kratos.take()
		require.Equal(t, 200, resp.status, "Kratos가 받은 요청: %+v", got)
		require.Len(t, got, 1)
		require.Equal(t, []string{"203.0.113.10"}, got[0].header.Values("True-Client-Ip"), "Kratos가 받은 요청: %+v", got)
		for _, name := range []string{"X-Forwarded-For", "X-Real-Ip", "Cf-Connecting-Ip", "Cf-Ipcity", "Cf-Ipcountry"} {
			assert.NotContains(t, got[0].header, name, "%s가 전달됨", name)
		}
	})
}
