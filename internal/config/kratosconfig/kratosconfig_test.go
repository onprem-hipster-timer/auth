package kratosconfig_test

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
)

func setEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, v := range envvar.Config {
		t.Setenv(v.Name, values[v.Name])
	}
}

func TestFromEnv(t *testing.T) {
	t.Run("훅 변수가 모두 비어 있으면 게스트 schema id만 있는 Hooks를 반환한다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_GUEST_SCHEMA_ID": "guest"})
		h, err := kratosconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, kratosconfig.Hooks{SchemaID: "guest"}, h)
	})
	t.Run("SECOND_FACTOR_ENABLED가 true이면 2단계 인증을 켠다", func(t *testing.T) {
		setEnv(t, map[string]string{"SECOND_FACTOR_ENABLED": "true"})
		h, err := kratosconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, kratosconfig.Hooks{SchemaID: "guest", SecondFactor: true}, h)
	})
	t.Run("SECOND_FACTOR_ENABLED를 읽을 수 없으면 오류를 반환한다", func(t *testing.T) {
		setEnv(t, map[string]string{"SECOND_FACTOR_ENABLED": "yes"})
		_, err := kratosconfig.FromEnv()
		require.Error(t, err)
	})
	t.Run("게스트 schema id를 비워 두면 기본값 guest를 쓴다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_GUEST_SCHEMA_ID": ""})
		h, err := kratosconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, "guest", h.SchemaID)
	})
	t.Run("게스트 schema id가 회원 schema id와 같으면 오류를 반환한다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_GUEST_SCHEMA_ID": kratosconfig.DefaultSchemaID})
		_, err := kratosconfig.FromEnv()
		require.EqualError(t, err, "KRATOS_GUEST_SCHEMA_ID가 회원 identity schema id(default)와 같음")
	})
	t.Run("KRATOS_HOOK_URL이 있으면 훅을 둔다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_HOOK_URL": "http://app:8000/internal/kratos/hooks/", "KRATOS_GUEST_SCHEMA_ID": "guest"})
		h, err := kratosconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, kratosconfig.Hooks{Enabled: true, SchemaID: "guest"}, h)
	})
}

// hookList는 Render 결과에서 key(점으로 구분한 설정 키)의 hooks 목록이다.
func hookList(t *testing.T, config map[string]any, key string) []map[string]any {
	t.Helper()
	node := any(config)
	for _, part := range strings.Split(key, ".") {
		m, _ := node.(map[string]any)
		node = m[part]
	}
	list, _ := node.(map[string]any)["hooks"].([]any)
	var out []map[string]any
	for _, item := range list {
		out = append(out, item.(map[string]any))
	}
	return out
}

func TestRender(t *testing.T) {
	out, err := kratosconfig.Render(kratosconfig.Hooks{Enabled: true, SchemaID: "guest-schema"})
	require.NoError(t, err)
	var config map[string]any
	require.NoError(t, json.Unmarshal(out, &config))
	for _, p := range kratosconfig.HookPoints {
		if p.WebHook == nil {
			continue
		}
		key, path := strings.TrimSuffix(p.Key(), ".hooks"), p.WebHook.Path
		t.Run(key+"의 첫 훅은 Envoy 훅 리스너의 "+path+"로 인증 설정 없이 POST하는 web hook이다", func(t *testing.T) {
			list := hookList(t, config, key)
			require.NotEmpty(t, list)
			require.Equal(t, "web_hook", list[0]["hook"])
			c := list[0]["config"].(map[string]any)
			require.Equal(t, "http://127.0.0.1:8082"+path, c["url"])
			require.Equal(t, "POST", c["method"])
			require.NotContains(t, c, "auth")
			require.Equal(t, true, c["response"].(map[string]any)["parse"])
			body, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(c["body"].(string), "base64://"))
			require.NoError(t, err)
			require.Contains(t, string(body), `!= "guest-schema" then error 'cancel'`)
			require.Contains(t, string(body), "identity_id: ctx.identity.id")
		})
	}
	t.Run("로그인 훅 다음에 require_verified_address, 비밀번호 변경 훅 다음에 revoke_active_sessions가 있다", func(t *testing.T) {
		login, password := hookList(t, config, "selfservice.flows.login.after.password"), hookList(t, config, "selfservice.flows.settings.after.password")
		require.Len(t, login, 2)
		require.Equal(t, "require_verified_address", login[1]["hook"])
		require.Len(t, password, 2)
		require.Equal(t, "revoke_active_sessions", password[1]["hook"])
	})
}

// kratosImageVolumes는 deploy/compose.yaml의 Kratos 이미지가 VOLUME으로 선언한 경로와 그 디렉터리의 소유자다
// (docker image inspect -f '{{json .Config.Volumes}}').
const kratosImageVolumes = `["/home/ory:uid=10000,gid=101", "/var/lib/sqlite:uid=10000,gid=101"]`

func TestComposeKratosVolumes(t *testing.T) {
	compose, err := os.ReadFile("../../../deploy/compose.yaml")
	require.NoError(t, err)
	services := 0
	for _, block := range strings.Split(string(compose), "\n\n") {
		if !strings.Contains(block, "    image: oryd/kratos:") {
			continue
		}
		services++
		assert.Contains(t, block, "\n    tmpfs: "+kratosImageVolumes+"\n", "Kratos 이미지 서비스가 %s를 tmpfs로 연결하지 않음", kratosImageVolumes)
	}
	require.Equal(t, 2, services, "Kratos 이미지 서비스 수")
}
