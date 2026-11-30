package kratosconfigtest

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"

	"github.com/onprem-hipster-timer/auth/internal/kratosconfig"
)

func setEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, v := range policy.ConfigEnvVars {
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
		if h, err := kratosconfig.FromEnv(); err != nil || h != (kratosconfig.Hooks{}) {
			t.Fatalf("%+v %v", h, err)
		}
	})
	t.Run("주소 끝의 슬래시를 제거하고 값을 읽는다", func(t *testing.T) {
		setEnv(t, hookEnv)
		h, err := kratosconfig.FromEnv()
		if err != nil || h.URL != "http://app:8000/internal/kratos/hooks" || h.Authorization != "Bearer hook-secret-1" || h.SchemaID != "guest" {
			t.Fatalf("%+v %v", h, err)
		}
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
			if err == nil || !strings.Contains(err.Error(), c.mention) || strings.Contains(err.Error(), "hook-secret") {
				t.Fatalf("오류 %v", err)
			}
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
		if out, err := kratosconfig.Render(kratosconfig.Hooks{}); err != nil || string(out) != "{}\n" {
			t.Fatalf("%q %v", out, err)
		}
	})

	out, err := kratosconfig.Render(kratosconfig.Hooks{URL: "http://app/hooks", Authorization: "Bearer hook-secret-1", SchemaID: "guest-schema"})
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(out, &config); err != nil {
		t.Fatal(err)
	}
	kratosYML, err := os.ReadFile("../../../deploy/kratos/kratos.yml")
	if err != nil {
		t.Fatal(err)
	}
	for key, path := range kratosconfig.HookPaths {
		t.Run(key+"의 첫 훅은 "+path+"로 Authorization 헤더를 붙여 호출하는 web hook이고, 나머지 훅은 kratos.yml에 있는 훅이다", func(t *testing.T) {
			list := hookList(t, config, key)
			if len(list) == 0 || list[0]["hook"] != "web_hook" {
				t.Fatalf("훅 %v", list)
			}
			c := list[0]["config"].(map[string]any)
			auth := c["auth"].(map[string]any)["config"].(map[string]any)
			if c["url"] != "http://app/hooks"+path || c["method"] != "POST" || auth["name"] != "Authorization" || auth["value"] != "Bearer hook-secret-1" ||
				auth["in"] != "header" || c["response"].(map[string]any)["parse"] != true {
				t.Fatalf("설정 %v", c)
			}
			body, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(c["body"].(string), "base64://"))
			if err != nil || !strings.Contains(string(body), `!= "guest-schema" then error 'cancel'`) || !strings.Contains(string(body), "identity_id: ctx.identity.id") {
				t.Fatalf("본문 %s", body)
			}
			for _, h := range list[1:] {
				if !strings.Contains(string(kratosYML), "- hook: "+h["hook"].(string)+"\n") {
					t.Fatalf("kratos.yml에 %s 훅이 없음", h["hook"])
				}
			}
		})
	}
	t.Run("로그인 훅 다음에 require_verified_address, 비밀번호 변경 훅 다음에 revoke_active_sessions가 있다", func(t *testing.T) {
		login, password := hookList(t, config, "selfservice.flows.login.after.password"), hookList(t, config, "selfservice.flows.settings.after.password")
		if len(login) != 2 || login[1]["hook"] != "require_verified_address" || len(password) != 2 || password[1]["hook"] != "revoke_active_sessions" {
			t.Fatalf("로그인 %v, 비밀번호 %v", login, password)
		}
	})
}

// kratosImageVolumes는 deploy/compose.yaml의 Kratos 이미지가 VOLUME으로 선언한 경로와 그 디렉터리의 소유자다
// (docker image inspect -f '{{json .Config.Volumes}}').
const kratosImageVolumes = `["/home/ory:uid=10000,gid=101", "/var/lib/sqlite:uid=10000,gid=101"]`

func TestComposeKratosVolumes(t *testing.T) {
	compose, err := os.ReadFile("../../../deploy/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	services := 0
	for _, block := range strings.Split(string(compose), "\n\n") {
		if !strings.Contains(block, "    image: oryd/kratos:") {
			continue
		}
		services++
		if !strings.Contains(block, "\n    tmpfs: "+kratosImageVolumes+"\n") {
			t.Errorf("Kratos 이미지 서비스가 %s를 tmpfs로 연결하지 않음:\n%s", kratosImageVolumes, block)
		}
	}
	if services != 2 {
		t.Fatalf("Kratos 이미지 서비스 %d개", services)
	}
}

func TestKratosOAuth2Provider(t *testing.T) {
	t.Run("deploy/kratos/kratos.yml의 oauth2_provider.url은 Hydra 관리 API 주소다", func(t *testing.T) {
		kratosYML, err := os.ReadFile("../../../deploy/kratos/kratos.yml")
		if err != nil {
			t.Fatal(err)
		}
		want := "\noauth2_provider:\n  url: http://" + net.JoinHostPort(layout.HydraAdminHost, strconv.Itoa(layout.HydraAdminPort)) + "\n"
		if !strings.Contains(string(kratosYML), want) {
			t.Fatalf("kratos.yml에 다음 설정이 없음:%s", want)
		}
	})
}
