package hydraconfig_test

import (
	"encoding/json"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"

	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
)

func TestRender(t *testing.T) {
	claims := []string{"b", "a"}
	out, err := hydraconfig.Render(claims)
	require.NoError(t, err)
	var config struct {
		Serve map[string]struct {
			Host string          `json:"host"`
			Port int             `json:"port"`
			TLS  map[string]bool `json:"tls"`
			// serve.tls(두 API의 기본값)에만 있다
			Enabled *bool `json:"enabled"`
		} `json:"serve"`
		Strategies struct {
			AccessToken string `json:"access_token"`
		} `json:"strategies"`
		OAuth2 struct {
			AllowedTopLevelClaims []string        `json:"allowed_top_level_claims"`
			RefreshTokenHook      string          `json:"refresh_token_hook"`
			PKCE                  map[string]bool `json:"pkce"`
		} `json:"oauth2"`
	}
	require.NoError(t, json.Unmarshal(out, &config))
	t.Run("공개 API는 layout.HydraHost:HydraPort, 관리 API는 layout.HydraAdminHost:HydraAdminPort에서 받는다", func(t *testing.T) {
		require.Equal(t, layout.HydraHost, config.Serve["public"].Host)
		require.Equal(t, layout.HydraPort, config.Serve["public"].Port)
		require.Equal(t, layout.HydraAdminHost, config.Serve["admin"].Host)
		require.Equal(t, layout.HydraAdminPort, config.Serve["admin"].Port)
	})
	t.Run("공개 API, 관리 API와 그 기본값(serve.tls)은 TLS를 끈다", func(t *testing.T) {
		require.Equal(t, map[string]bool{"enabled": false}, config.Serve["public"].TLS)
		require.Equal(t, map[string]bool{"enabled": false}, config.Serve["admin"].TLS)
		require.NotNil(t, config.Serve["tls"].Enabled)
		require.False(t, *config.Serve["tls"].Enabled)
	})
	t.Run("액세스 토큰은 JWT다", func(t *testing.T) {
		require.Equal(t, "jwt", config.Strategies.AccessToken)
	})
	t.Run("액세스 토큰의 최상위 클레임은 받은 이름을 같은 순서로 허용한다", func(t *testing.T) {
		require.Equal(t, claims, config.OAuth2.AllowedTopLevelClaims)
	})
	t.Run("리프레시 토큰 훅은 승인 서비스의 RefreshHookPath다", func(t *testing.T) {
		want := "http://" + net.JoinHostPort(layout.ConsentHost, strconv.Itoa(layout.ConsentPort)) + layout.RefreshHookPath
		require.Equal(t, want, config.OAuth2.RefreshTokenHook)
	})
	t.Run("PKCE는 공개 클라이언트에만 요구한다", func(t *testing.T) {
		require.Equal(t, map[string]bool{"enforced_for_public_clients": true}, config.OAuth2.PKCE)
	})
}

func TestComposeEnvironment(t *testing.T) {
	compose, err := os.ReadFile("../../../deploy/compose.yaml")
	require.NoError(t, err)
	_, hydra, ok := strings.Cut(string(compose), "\n  hydra:\n")
	require.True(t, ok, "deploy/compose.yaml에 hydra 서비스가 없음")
	_, block, ok := strings.Cut(hydra, "\n    environment:\n")
	require.True(t, ok, "hydra 서비스에 environment가 없음")
	env := map[string]string{}
	for line := range strings.Lines(block) {
		if !strings.HasPrefix(line, "      ") {
			break
		}
		if name, value, ok := strings.Cut(strings.TrimSpace(line), ": "); ok && !strings.HasPrefix(name, "#") {
			env[name] = value
		}
	}
	t.Run("ComposeEnvironment는 deploy/compose.yaml의 hydra 서비스가 environment로 넣는 이름 전부다", func(t *testing.T) {
		var names []string
		for name := range env {
			names = append(names, name)
		}
		require.Equal(t, slices.Sorted(slices.Values(names)), slices.Sorted(slices.Values(hydraconfig.ComposeEnvironment)))
	})
	t.Run("URLS_CONSENT는 AUTH_PUBLIC_URL 뒤에 layout.ConsentPath를 붙인 값이다", func(t *testing.T) {
		require.Equal(t, "${AUTH_PUBLIC_URL:?AUTH_PUBLIC_URL이 필요함}"+layout.ConsentPath, env["URLS_CONSENT"])
	})
}
