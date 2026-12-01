package kratosconfig_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
)

// submitFlows는 플로우마다 제출 경로가 받는 method(Kratos 명세)다.
func submitFlows() map[string][]string {
	flows := map[string][]string{}
	for flow, path := range map[string]string{
		"login": layout.LoginSubmitPath, "registration": layout.RegistrationSubmitPath, "settings": layout.SettingsSubmitPath,
	} {
		flows[flow] = []string{}
		for _, m := range policy.SubmitMethods(path) {
			flows[flow] = append(flows[flow], m.Method)
		}
	}
	return flows
}

// schemaMethods는 Kratos v26.2.0 설정 스키마(embedx/config.schema.json)의 selfservice.flows.<플로우>.after가 훅 목록을 받는
// method다.
var schemaMethods = map[string][]string{
	"login":        {"code", "lookup_secret", "oidc", "passkey", "password", "totp", "webauthn"},
	"registration": {"code", "oidc", "passkey", "password", "webauthn"},
	"settings":     {"lookup_secret", "oidc", "passkey", "password", "profile", "totp", "webauthn"},
	"recovery":     {},
	"verification": {},
}

func TestHookPointsCoverSubmitMethods(t *testing.T) {
	t.Run("login, registration, settings 제출 경로가 받는 method는 모두 HookPoints에 행이 있다", func(t *testing.T) {
		flows := submitFlows()
		require.NotEmpty(t, flows["login"])
		assert.Empty(t, kratosconfig.Undecided(kratosconfig.HookPoints, flows))
	})
}

func TestUndecided(t *testing.T) {
	points := []kratosconfig.HookPoint{
		{Flow: "login", Method: "password", Managed: true},
		{Flow: "login", Method: kratosconfig.FlowWide, Managed: true},
		{Flow: "login", Method: "magic"},
		{Flow: "recovery", Method: kratosconfig.FlowWide, Managed: true},
	}
	t.Run("명세에 있는데 행이 없는 method는 플로우와 method 이름을 적어 알린다", func(t *testing.T) {
		got := kratosconfig.Undecided(points, map[string][]string{"login": {"password", "magic", "sms"}, "settings": {"profile"}})
		require.Equal(t, []string{
			"login 플로우의 method sms에 대한 결정이 HookPoints에 없음",
			"settings 플로우의 method profile에 대한 결정이 HookPoints에 없음",
		}, got)
	})
	t.Run("명세에서 사라진 method의 행도 알린다", func(t *testing.T) {
		got := kratosconfig.Undecided(points, map[string][]string{"login": {"password"}})
		require.Equal(t, []string{"HookPoints의 login 플로우 method magic는 제출 경로가 받지 않음"}, got)
	})
	t.Run("모든 method에 행이 있으면 빈 목록이다", func(t *testing.T) {
		assert.Empty(t, kratosconfig.Undecided(points, map[string][]string{"login": {"magic", "password"}}))
	})
}

func TestHookPointsTable(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range kratosconfig.HookPoints {
		t.Run(p.Key()+"는 한 번만 나온다", func(t *testing.T) {
			require.False(t, seen[p.Key()])
			seen[p.Key()] = true
		})
		if !p.Managed {
			t.Run("관리하지 않는 "+p.Key()+"에는 훅이 없다", func(t *testing.T) {
				assert.Nil(t, p.WebHook)
				assert.Empty(t, p.Hooks)
			})
			continue
		}
		t.Run("관리하는 "+p.Key()+"는 Kratos 설정 스키마가 받는 키다", func(t *testing.T) {
			methods, ok := schemaMethods[p.Flow]
			require.True(t, ok, "플로우 %s", p.Flow)
			assert.True(t, p.Method == kratosconfig.FlowWide || slices.Contains(methods, p.Method))
		})
	}
}

func TestRenderHookPoints(t *testing.T) {
	withURL := rendered(t, kratosconfig.Hooks{URL: "http://app/hooks", Authorization: "Bearer k", SchemaID: "guest"})
	withoutURL := rendered(t, kratosconfig.Hooks{SchemaID: "guest"})
	for _, p := range kratosconfig.HookPoints {
		if !p.Managed {
			t.Run("관리하지 않는 "+p.Key()+"는 추가 설정에 없다", func(t *testing.T) {
				for _, config := range []map[string]any{withURL, withoutURL} {
					assert.False(t, has(config, p.Key()))
				}
			})
			continue
		}
		want := append([]string{}, p.Hooks...)
		t.Run("훅 주소가 없으면 "+p.Key()+"는 web hook 없이 정한 훅만 순서대로 담는다", func(t *testing.T) {
			require.Equal(t, want, hookNames(t, withoutURL, p.Key()))
		})
		if p.WebHook != nil {
			want = append([]string{"web_hook"}, want...)
		}
		t.Run("훅 주소가 있으면 "+p.Key()+"는 web hook을 맨 앞에 두고 정한 훅을 순서대로 담는다", func(t *testing.T) {
			require.Equal(t, want, hookNames(t, withURL, p.Key()))
		})
	}
}

// has는 config에 key(점으로 구분한 설정 키)가 있는지 답한다.
func has(config map[string]any, key string) bool {
	node := any(config)
	for _, part := range strings.Split(key, ".") {
		m, ok := node.(map[string]any)
		if !ok {
			return false
		}
		if node, ok = m[part]; !ok {
			return false
		}
	}
	return true
}
