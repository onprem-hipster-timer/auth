package settings

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
)

func TestHookPoints(t *testing.T) {
	t.Run("시점마다 한 줄에 web hook을 먼저 적고, 빈 목록과 정하지 않는 시점을 구분한다", func(t *testing.T) {
		points := []kratosconfig.HookPoint{
			{Flow: "login", Method: "password", Managed: true, WebHook: &kratosconfig.WebHook{Path: "/login"}, Hooks: []string{"a", "b"}},
			{Flow: "login", Method: kratosconfig.FlowWide, Managed: true},
			{Flow: "login", Method: "saml"},
		}
		want := "<!-- hook-points:start -->\n\n" +
			"| 플로우 | method | 훅 | 결정 |\n" +
			"| --- | --- | --- | --- |\n" +
			"| `login` | `password` | `web_hook`(`/login`, 훅 주소가 있을 때), `a`, `b` | config가 정함 |\n" +
			"| `login` | 모든 method(`after.hooks`) | 빈 목록 | config가 정함 |\n" +
			"| `login` | `saml` | - | config가 정하지 않음 |\n" +
			"\n<!-- hook-points:end -->\n"
		require.Equal(t, want, HookPoints(points))
	})
}
