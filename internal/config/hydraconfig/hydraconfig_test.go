package hydraconfig_test

import (
	"encoding/json"
	"maps"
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
	out, err := hydraconfig.Render(claims, []string{"mcp:read", "mcp:write"})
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
			AccessToken string            `json:"access_token"`
			JWT         map[string]string `json:"jwt"`
		} `json:"strategies"`
		URLs struct {
			IdentityProvider map[string]string `json:"identity_provider"`
		} `json:"urls"`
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
	t.Run("액세스 토큰은 허용한 scope를 scp와 scope 클레임에 모두 담는다", func(t *testing.T) {
		require.Equal(t, map[string]string{"scope_claim": "both"}, config.Strategies.JWT)
	})
	t.Run("액세스 토큰의 최상위 클레임은 받은 이름을 같은 순서로 허용한다", func(t *testing.T) {
		require.Equal(t, claims, config.OAuth2.AllowedTopLevelClaims)
	})
	t.Run("리프레시 토큰 훅은 인가 서비스의 RefreshHookPath다", func(t *testing.T) {
		want := "http://" + net.JoinHostPort(layout.ConsentHost, strconv.Itoa(layout.ConsentPort)) + layout.RefreshHookPath
		require.Equal(t, want, config.OAuth2.RefreshTokenHook)
	})
	t.Run("로그아웃 때 Kratos 세션을 끝내는 주소는 Kratos 관리 API다", func(t *testing.T) {
		want := "http://" + net.JoinHostPort(layout.KratosAdminHost, strconv.Itoa(layout.KratosAdminPort))
		require.Equal(t, map[string]string{"url": want}, config.URLs.IdentityProvider)
	})
	t.Run("scope가 있으면 PKCE를 모든 클라이언트에 요구한다", func(t *testing.T) {
		require.Equal(t, map[string]bool{"enforced": true, "enforced_for_public_clients": true}, config.OAuth2.PKCE)
	})
}

func TestRenderScopes(t *testing.T) {
	for name, c := range map[string]struct{ scopes, want []string }{
		"discovery 문서에 더할 scope는 받은 scope를 같은 순서로 적는다": {[]string{"mcp:read", "mcp:write"}, []string{"mcp:read", "mcp:write"}},
		"discovery 문서에 더할 scope가 없으면 빈 목록이다":           {nil, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := hydraconfig.Render([]string{"a"}, c.scopes)
			require.NoError(t, err)
			var config struct {
				Webfinger struct {
					OIDCDiscovery struct {
						SupportedScope []string `json:"supported_scope"`
					} `json:"oidc_discovery"`
				} `json:"webfinger"`
			}
			require.NoError(t, json.Unmarshal(out, &config))
			require.Equal(t, c.want, config.Webfinger.OIDCDiscovery.SupportedScope)
		})
	}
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
	t.Run("EnvironmentKeys는 ComposeEnvironment의 변수마다 Hydra가 같은 설정으로 읽는 키다", func(t *testing.T) {
		require.Equal(t, slices.Sorted(slices.Values(hydraconfig.ComposeEnvironment)), slices.Sorted(maps.Keys(hydraconfig.EnvironmentKeys)))
		for name, key := range hydraconfig.EnvironmentKeys {
			require.Equal(t, strings.ToLower(strings.ReplaceAll(name, "_", ".")), strings.ReplaceAll(key, "_", "."), name)
		}
	})
	t.Run("URLS_CONSENT는 AUTH_PUBLIC_URL 뒤에 layout.ConsentPath를 붙인 값이다", func(t *testing.T) {
		require.Equal(t, "${AUTH_PUBLIC_URL:?AUTH_PUBLIC_URL이 필요함}"+layout.ConsentPath, env["URLS_CONSENT"])
	})
	t.Run("URLS_LOGOUT은 AUTH_PUBLIC_URL 뒤에 인가 서비스로 가는 layout.LogoutPath를 붙인 값이다", func(t *testing.T) {
		require.Equal(t, "${AUTH_PUBLIC_URL:?AUTH_PUBLIC_URL이 필요함}"+layout.LogoutPath, env["URLS_LOGOUT"])
		require.True(t, layout.ToConsent(layout.LogoutPath), "%s가 인가 서비스로 가지 않음", layout.LogoutPath)
	})
	t.Run("URLS_POST_LOGOUT_REDIRECT는 AUTH_PUBLIC_URL 뒤에 /를 붙인 값이다", func(t *testing.T) {
		require.Equal(t, "${AUTH_PUBLIC_URL:?AUTH_PUBLIC_URL이 필요함}/", env["URLS_POST_LOGOUT_REDIRECT"])
	})
}

// composeService는 deploy/compose.yaml의 service 서비스 항목에서 주석을 뺀 줄과, 그 밖의 주석 아닌 줄 중 service를 담은 줄의 수다.
func composeService(t *testing.T, service string) (lines []string, mentions int) {
	t.Helper()
	compose, err := os.ReadFile("../../../deploy/compose.yaml")
	require.NoError(t, err)
	in := false
	for line := range strings.Lines(string(compose)) {
		line = strings.TrimRight(line, "\n")
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			in = line == "  "+service+":"
		}
		switch {
		case in:
			lines = append(lines, line)
		case strings.Contains(line, service):
			mentions++
		}
	}
	require.NotEmpty(t, lines, "deploy/compose.yaml에 %s 서비스가 없음", service)
	return lines, mentions
}

// configFiles는 lines의 command에서 -c 뒤에 적은 설정 파일이다.
func configFiles(t *testing.T, lines []string) []string {
	t.Helper()
	for _, line := range lines {
		if value, ok := strings.CutPrefix(line, "    command: "); ok {
			var command, files []string
			require.NoError(t, json.Unmarshal([]byte(value), &command), "command %s", value)
			for i, arg := range command {
				if arg == "-c" && i+1 < len(command) {
					files = append(files, command[i+1])
				}
			}
			return files
		}
	}
	require.Fail(t, "command가 없음")
	return nil
}

func TestComposeJanitor(t *testing.T) {
	janitor, mentions := composeService(t, "hydra-janitor")
	serve, _ := composeService(t, "hydra")
	t.Run("hydra-janitor는 hydra 서비스의 설정을 그대로 쓰고 cleanup 프로필로만 실행된다", func(t *testing.T) {
		require.Contains(t, janitor, "    extends: hydra")
		require.Contains(t, janitor, "    profiles: [cleanup]")
	})
	t.Run("hydra-janitor는 hydra와 같은 설정 파일을 같은 순서로 읽는다", func(t *testing.T) {
		require.NotEmpty(t, configFiles(t, serve))
		require.Equal(t, configFiles(t, serve), configFiles(t, janitor))
	})
	t.Run("hydra-janitor는 토큰과 요청을 모두 지운다", func(t *testing.T) {
		command := strings.Join(janitor, "\n")
		require.Contains(t, command, `"--tokens"`)
		require.Contains(t, command, `"--requests"`)
	})
	t.Run("hydra-janitor에 의존하는 서비스가 없다", func(t *testing.T) {
		require.Zero(t, mentions)
	})
}
