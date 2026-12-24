package hydraconfig_test

import (
	"encoding/json"
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestRenderURLClients(t *testing.T) {
	render := func(t *testing.T, scopes []string) map[string]any {
		t.Helper()
		out, err := hydraconfig.Render([]string{"a"}, scopes)
		require.NoError(t, err)
		var config map[string]any
		require.NoError(t, json.Unmarshal(out, &config))
		return config
	}
	t.Run("scope가 있으면 Hydra가 사설 주소로 요청하지 않게 하고 리프레시 토큰 훅과 Kratos 세션을 끝내는 주소만 예외로 둔다", func(t *testing.T) {
		hook := "http://" + net.JoinHostPort(layout.ConsentHost, strconv.Itoa(layout.ConsentPort)) + layout.RefreshHookPath
		sessions := "http://" + net.JoinHostPort(layout.KratosAdminHost, strconv.Itoa(layout.KratosAdminPort)) + "/admin/sessions/*"
		require.Equal(t, map[string]any{"http": map[string]any{
			"disallow_private_ip_ranges": true, "private_ip_exception_urls": []any{hook, sessions},
		}}, render(t, []string{"mcp:read"})["clients"])
	})
	t.Run("scope가 없으면 사설 주소 설정이 없고 PKCE는 공개 클라이언트에만 요구한다", func(t *testing.T) {
		config := render(t, nil)
		require.NotContains(t, config, "clients")
		require.Equal(t, map[string]any{"enforced_for_public_clients": true}, config["oauth2"].(map[string]any)["pkce"])
	})
}
