package kratosconfig_test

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

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
)

// rendered는 h로 만든 Kratos 추가 설정이다.
func rendered(t *testing.T, h kratosconfig.Hooks) map[string]any {
	t.Helper()
	out, err := kratosconfig.Render(h)
	require.NoError(t, err)
	var config map[string]any
	require.NoError(t, json.Unmarshal(out, &config))
	return config
}

// valueAt은 config의 key(점으로 구분한 설정 키) 값이다.
func valueAt(t *testing.T, config map[string]any, key string) any {
	t.Helper()
	node := any(config)
	for _, part := range strings.Split(key, ".") {
		m, ok := node.(map[string]any)
		require.True(t, ok, "%s의 %s가 객체가 아님", key, part)
		node, ok = m[part]
		require.True(t, ok, "%s가 없음", key)
	}
	return node
}

// hookNames는 config의 key(점으로 구분한 설정 키) 목록에 있는 훅 이름이다.
func hookNames(t *testing.T, config map[string]any, key string) []string {
	t.Helper()
	names := []string{}
	for _, item := range valueAt(t, config, key).([]any) {
		names = append(names, item.(map[string]any)["hook"].(string))
	}
	return names
}

func TestRenderSettings(t *testing.T) {
	config := rendered(t, kratosconfig.Hooks{SchemaID: "visitor"})
	hydraAdmin := "http://" + net.JoinHostPort(layout.HydraAdminHost, strconv.Itoa(layout.HydraAdminPort))
	for key, want := range map[string]any{
		"serve.public.host":                           layout.KratosHost,
		"serve.public.port":                           float64(layout.KratosPort),
		"serve.admin.host":                            layout.KratosAdminHost,
		"serve.admin.port":                            float64(layout.KratosAdminPort),
		"oauth2_provider.url":                         hydraAdmin,
		"selfservice.flows.recovery.use":              "code",
		"selfservice.flows.verification.use":          "code",
		"feature_flags.use_continue_with_transitions": true,
		"feature_flags.choose_recovery_address":       false,
		"identity.default_schema_id":                  kratosconfig.DefaultSchemaID,
	} {
		t.Run(key+"는 "+toString(want)+"이다", func(t *testing.T) {
			require.Equal(t, want, valueAt(t, config, key))
		})
	}
	for key, want := range map[string][]string{
		"selfservice.flows.login.after.password.hooks":        {"require_verified_address"},
		"selfservice.flows.registration.after.password.hooks": {"show_verification_ui"},
		"selfservice.flows.registration.after.oidc.hooks":     {"session"},
		"selfservice.flows.settings.after.password.hooks":     {"revoke_active_sessions"},
		"selfservice.flows.settings.after.profile.hooks":      {},
		"selfservice.flows.settings.after.oidc.hooks":         {},
		"selfservice.flows.recovery.after.hooks":              {"revoke_active_sessions"},
		"selfservice.flows.login.after.hooks":                 {},
		"selfservice.flows.registration.after.hooks":          {},
		"selfservice.flows.settings.after.hooks":              {},
		"selfservice.flows.verification.after.hooks":          {},
	} {
		t.Run("훅 주소가 없으면 "+key+"는 "+strings.Join(want, ", ")+"만 담는다", func(t *testing.T) {
			require.Equal(t, want, hookNames(t, config, key))
		})
	}
	t.Run("훅 주소가 있으면 훅 목록은 web hook 다음에 같은 훅을 담는다", func(t *testing.T) {
		withHooks := rendered(t, kratosconfig.Hooks{URL: "http://app/hooks", Authorization: "Bearer k", SchemaID: "guest"})
		require.Equal(t, []string{"web_hook", "require_verified_address"}, hookNames(t, withHooks, "selfservice.flows.login.after.password.hooks"))
		require.Equal(t, []string{"web_hook", "revoke_active_sessions"}, hookNames(t, withHooks, "selfservice.flows.settings.after.password.hooks"))
		require.Equal(t, []string{"web_hook"}, hookNames(t, withHooks, "selfservice.flows.settings.after.profile.hooks"))
	})
}

func TestRenderTLSOff(t *testing.T) {
	config := rendered(t, kratosconfig.Hooks{})
	for _, listener := range []string{"public", "admin"} {
		t.Run(listener+" API의 TLS 인증서와 키는 경로와 base64 모두 빈 값이다", func(t *testing.T) {
			want := map[string]any{"path": "", "base64": ""}
			require.Equal(t, map[string]any{"cert": want, "key": want}, valueAt(t, config, "serve."+listener+".tls"))
		})
	}
}

func TestRenderIdentitySchemas(t *testing.T) {
	ids := func(config map[string]any) []string {
		var out []string
		for _, s := range valueAt(t, config, "identity.schemas").([]any) {
			out = append(out, s.(map[string]any)["id"].(string))
		}
		return out
	}
	t.Run("identity schema 목록은 회원 schema와 게스트 schema id의 schema다", func(t *testing.T) {
		require.Equal(t, []string{kratosconfig.DefaultSchemaID, "visitor"}, ids(rendered(t, kratosconfig.Hooks{SchemaID: "visitor"})))
	})
	t.Run("게스트 schema id가 비어 있으면 회원 schema만 담는다", func(t *testing.T) {
		require.Equal(t, []string{kratosconfig.DefaultSchemaID}, ids(rendered(t, kratosconfig.Hooks{})))
	})
}

func toString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// composeEnvironment는 deploy/compose.yaml의 service 서비스 environment 항목이다(이름과 값).
func composeEnvironment(t *testing.T, service string) map[string]string {
	t.Helper()
	compose, err := os.ReadFile("../../../deploy/compose.yaml")
	require.NoError(t, err)
	env := map[string]string{}
	in, inEnv := false, false
	for line := range strings.Lines(string(compose)) {
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") && !strings.HasPrefix(line, "  #"):
			in = line == "  "+service+":"
		case in && strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "     ") && !strings.HasPrefix(line, "    #"):
			inEnv = line == "    environment:"
		case in && inEnv && strings.HasPrefix(line, "      ") && !strings.HasPrefix(line, "      #"):
			name, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
			env[name] = value
		}
	}
	require.NotEmpty(t, env, "deploy/compose.yaml의 %s 서비스에 environment가 없음", service)
	return env
}

func TestComposeEnvironment(t *testing.T) {
	env := composeEnvironment(t, "kratos")
	t.Run("ComposeEnvironment는 deploy/compose.yaml의 kratos 서비스가 environment로 넣는 이름 전부다", func(t *testing.T) {
		names := slices.Sorted(func(yield func(string) bool) {
			for k := range env {
				if !yield(k) {
					return
				}
			}
		})
		require.Equal(t, names, slices.Sorted(slices.Values(kratosconfig.ComposeEnvironment)))
	})
	t.Run("EnvironmentKeys는 ComposeEnvironment의 변수마다 Kratos가 같은 설정으로 읽는 키다", func(t *testing.T) {
		require.Equal(t, slices.Sorted(slices.Values(kratosconfig.ComposeEnvironment)), slices.Sorted(maps.Keys(kratosconfig.EnvironmentKeys)))
		for name, key := range kratosconfig.EnvironmentKeys {
			require.Equal(t, strings.ToLower(strings.ReplaceAll(name, "_", ".")), strings.ReplaceAll(key, "_", "."), name)
		}
	})
	t.Run("SERVE_PUBLIC_BASE_URL은 AUTH_PUBLIC_URL 뒤에 layout.IdentityPrefix를 붙인 값이다", func(t *testing.T) {
		require.Equal(t, "${AUTH_PUBLIC_URL:?AUTH_PUBLIC_URL이 필요함}"+layout.IdentityPrefix, env["SERVE_PUBLIC_BASE_URL"])
	})
}
