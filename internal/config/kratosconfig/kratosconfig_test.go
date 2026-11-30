package kratosconfig_test

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
)

func setEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, v := range envvar.Config {
		t.Setenv(v.Name, values[v.Name])
	}
}

var hookEnv = map[string]string{
	"KRATOS_HOOK_URL": "http://app:8000/internal/kratos/hooks/", "KRATOS_HOOK_AUTHORIZATION": "Bearer hook-secret-1",
	"KRATOS_GUEST_SCHEMA_ID": "guest",
}

func TestFromEnv(t *testing.T) {
	t.Run("훅 변수가 모두 비어 있으면 빈 Hooks를 반환한다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_GUEST_SCHEMA_ID": "guest"})
		h, err := kratosconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, kratosconfig.Hooks{}, h)
	})
	t.Run("주소 끝의 슬래시를 제거하고 값을 읽는다", func(t *testing.T) {
		setEnv(t, hookEnv)
		h, err := kratosconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, "http://app:8000/internal/kratos/hooks", h.URL)
		require.Equal(t, "Bearer hook-secret-1", h.Authorization)
		require.Equal(t, "guest", h.SchemaID)
	})
	for _, c := range []struct{ name, key, value, mention string }{
		{"주소만 비우면", "KRATOS_HOOK_URL", "", "함께"},
		{"Authorization 값만 비우면", "KRATOS_HOOK_AUTHORIZATION", "", "함께"},
		{"주소가 http, https가 아니면", "KRATOS_HOOK_URL", "ftp://app/hooks", "KRATOS_HOOK_URL"},
		{"주소에 쿼리 문자열이 있으면", "KRATOS_HOOK_URL", "http://app/hooks?x=1", "KRATOS_HOOK_URL"},
		{"Authorization 값에 줄바꿈이 있으면", "KRATOS_HOOK_AUTHORIZATION", "Bearer hook-secret\n1", "KRATOS_HOOK_AUTHORIZATION"},
		{"게스트 schema id가 비어 있으면", "KRATOS_GUEST_SCHEMA_ID", "", "KRATOS_GUEST_SCHEMA_ID"},
	} {
		t.Run(c.name+" 헤더 값이 들어 있지 않은 오류를 반환한다", func(t *testing.T) {
			values := map[string]string{}
			for k, v := range hookEnv {
				values[k] = v
			}
			values[c.key] = c.value
			setEnv(t, values)
			_, err := kratosconfig.FromEnv()
			require.Error(t, err)
			require.Contains(t, err.Error(), c.mention)
			require.NotContains(t, err.Error(), "hook-secret")
		})
	}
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
	t.Run("훅이 없으면 빈 객체다", func(t *testing.T) {
		out, err := kratosconfig.Render(kratosconfig.Hooks{})
		require.NoError(t, err)
		require.Equal(t, "{}\n", string(out))
	})

	out, err := kratosconfig.Render(kratosconfig.Hooks{URL: "http://app/hooks", Authorization: "Bearer hook-secret-1", SchemaID: "guest-schema"})
	require.NoError(t, err)
	var config map[string]any
	require.NoError(t, json.Unmarshal(out, &config))
	kratosYML, err := os.ReadFile("../../../deploy/kratos/kratos.yml")
	require.NoError(t, err)
	for key, path := range kratosconfig.HookPaths {
		t.Run(key+"의 첫 훅은 "+path+"로 Authorization 헤더를 붙여 호출하는 web hook이고, 나머지 훅은 kratos.yml에 있는 훅이다", func(t *testing.T) {
			list := hookList(t, config, key)
			require.NotEmpty(t, list)
			require.Equal(t, "web_hook", list[0]["hook"])
			c := list[0]["config"].(map[string]any)
			auth := c["auth"].(map[string]any)["config"].(map[string]any)
			require.Equal(t, "http://app/hooks"+path, c["url"])
			require.Equal(t, "POST", c["method"])
			require.Equal(t, "Authorization", auth["name"])
			require.Equal(t, "Bearer hook-secret-1", auth["value"])
			require.Equal(t, "header", auth["in"])
			require.Equal(t, true, c["response"].(map[string]any)["parse"])
			body, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(c["body"].(string), "base64://"))
			require.NoError(t, err)
			require.Contains(t, string(body), `!= "guest-schema" then error 'cancel'`)
			require.Contains(t, string(body), "identity_id: ctx.identity.id")
			for _, h := range list[1:] {
				require.Contains(t, string(kratosYML), "- hook: "+h["hook"].(string)+"\n", "kratos.yml에 %s 훅이 없음", h["hook"])
			}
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

func TestKratosOAuth2Provider(t *testing.T) {
	t.Run("deploy/kratos/kratos.yml의 oauth2_provider.url은 Hydra 관리 API 주소다", func(t *testing.T) {
		kratosYML, err := os.ReadFile("../../../deploy/kratos/kratos.yml")
		require.NoError(t, err)
		want := "\noauth2_provider:\n  url: http://" + net.JoinHostPort(layout.HydraAdminHost, strconv.Itoa(layout.HydraAdminPort)) + "\n"
		require.Contains(t, string(kratosYML), want)
	})
}
