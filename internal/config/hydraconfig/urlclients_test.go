package hydraconfig_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
)

func TestRenderURLClients(t *testing.T) {
	for name, scopes := range map[string][]string{"있어도": {"mcp:read"}, "없어도": nil} {
		t.Run("scope가 "+name+" Hydra가 요청하는 주소를 제한하지 않고 PKCE는 공개 클라이언트에만 요구한다", func(t *testing.T) {
			out, err := hydraconfig.Render([]string{"a"}, scopes)
			require.NoError(t, err)
			var config map[string]any
			require.NoError(t, json.Unmarshal(out, &config))
			require.NotContains(t, config, "clients")
			require.Equal(t, map[string]any{"enforced_for_public_clients": true}, config["oauth2"].(map[string]any)["pkce"])
		})
	}
}
