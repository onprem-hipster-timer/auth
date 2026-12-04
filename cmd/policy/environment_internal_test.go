package main

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/template"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

// environmentCases는 운영자의 .env 예시다. requiredEnv에 더하는 값이며, 적지 않은 변수는 빈 값이다.
var environmentCases = map[string]map[string]string{
	"필수 값만 있으면": nil,
	"연결 옵션과 서비스별 계정이 있으면": {
		"DATABASE_URL": "postgres://db:5432", "DATABASE_OPTIONS": "sslmode=require&connect_timeout=5",
		"KRATOS_DATABASE_USER": "kratos_user", "KRATOS_DATABASE_PASSWORD": "p%40ss",
		"HYDRA_DATABASE_USER": "hydra_user", "HYDRA_DATABASE_PASSWORD": "pw2",
	},
	"서비스별 계정만 있으면": {
		"DATABASE_URL": "postgres://db:5432", "KRATOS_DATABASE": "auth_kratos", "HYDRA_DATABASE": "auth_hydra",
		"KRATOS_DATABASE_USER": "k", "KRATOS_DATABASE_PASSWORD": "kp", "HYDRA_DATABASE_USER": "h", "HYDRA_DATABASE_PASSWORD": "hp",
	},
	"화면 주소와 유효 시간이 있으면": {
		"DATABASE_OPTIONS": "sslmode=disable", "KRATOS_LOGIN_UI_URL": "https://app.example.com/login.html",
		"KRATOS_ERROR_UI_URL": "https://app.example.com/error.html", "KRATOS_SETTINGS_UI_URL": "https://app.example.com/s.html",
		"ACCESS_TOKEN_TTL": "7m", "REFRESH_TOKEN_TTL": "48h",
	},
}

// composeServiceEnvironment는 deploy/compose.yaml의 service 서비스 environment(이름 → 보간 전 값)다.
func composeServiceEnvironment(t *testing.T, service string) map[string]string {
	t.Helper()
	data, err := os.ReadFile("../../deploy/compose.yaml")
	require.NoError(t, err)
	var compose struct {
		Services map[string]struct {
			Environment map[string]string `json:"environment"`
		} `json:"services"`
	}
	require.NoError(t, yaml.Unmarshal(data, &compose))
	env := compose.Services[service].Environment
	require.NotEmpty(t, env, "deploy/compose.yaml의 %s 서비스에 environment가 없음", service)
	return env
}

// interpolate는 environment의 값을 docker compose와 같은 방법으로 보간한다. env.example처럼 config가 읽는 변수는 모두 .env에 있다.
func interpolate(t *testing.T, environment, env map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name, value := range environment {
		got, err := template.Substitute(value, func(name string) (string, bool) {
			v, ok := env[name]
			return v, ok
		})
		require.NoError(t, err, name)
		out[name] = got
	}
	return out
}

func TestComposeEnvironmentMatchesCompose(t *testing.T) {
	kratosCompose := composeServiceEnvironment(t, "kratos")
	hydraCompose := composeServiceEnvironment(t, "hydra")
	for name, change := range environmentCases {
		t.Run(name+" kratos, hydra 환경 파일의 값은 deploy/compose.yaml의 environment가 넣는 값과 같다", func(t *testing.T) {
			clearConfigEnv(t)
			env := map[string]string{}
			for _, v := range serviceEnvVars {
				env[v.Name] = requiredEnv[v.Name]
			}
			maps.Copy(env, change)
			for k, v := range env {
				t.Setenv(k, v)
			}
			require.NoError(t, checkServiceEnv())
			kratos, hydra := composeEnvironment()
			require.Equal(t, interpolate(t, kratosCompose, env), kratos)
			require.Equal(t, interpolate(t, hydraCompose, env), hydra)
		})
	}
}

func TestWriteConfigEnvironmentFiles(t *testing.T) {
	clearConfigEnv(t)
	dir, envDir := t.TempDir(), t.TempDir()
	out, err := configArgs([]string{"--kratos-environment", envDir + "/kratos.json", "--hydra-environment", envDir + "/hydra.json"})
	require.NoError(t, err)
	out.hookClient = t.TempDir()
	require.NoError(t, writeConfig(dir, out))
	read := func(path string) map[string]any {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		var config map[string]any
		require.NoError(t, json.Unmarshal(data, &config))
		return config
	}
	kratos, hydra := read(out.kratos), read(out.hydra)
	t.Run("환경 파일은 받은 경로에만 쓰고 설정 디렉터리에는 세 파일만 있다", func(t *testing.T) {
		entries, _ := os.ReadDir(dir)
		require.Len(t, entries, 3)
	})
	t.Run("환경 파일은 소유자와 그룹만 읽는다", func(t *testing.T) {
		for _, path := range []string{out.kratos, out.hydra} {
			info, err := os.Stat(path)
			require.NoError(t, err)
			require.Equal(t, os.FileMode(0o640), info.Mode().Perm(), path)
		}
	})
	t.Run("비밀 값은 값 하나짜리 목록이다", func(t *testing.T) {
		require.Equal(t, []any{requiredEnv["KRATOS_SECRETS_CIPHER"]}, kratos["secrets"].(map[string]any)["cipher"])
		require.Equal(t, []any{requiredEnv["HYDRA_SECRETS_SYSTEM"]}, hydra["secrets"].(map[string]any)["system"])
	})
	t.Run("점으로 구분한 설정 키는 중첩한 객체다", func(t *testing.T) {
		require.Equal(t, "https://auth.example.com/identity/", kratos["serve"].(map[string]any)["public"].(map[string]any)["base_url"])
		require.Equal(t, "https://auth.example.com/", hydra["urls"].(map[string]any)["self"].(map[string]any)["issuer"])
		require.Equal(t, "postgres://user:pw@db:5432/hydra?", hydra["dsn"])
	})
	t.Run("Hydra의 로그아웃 주소는 인가 서비스의 로그아웃 경로이고 기본 이동 주소는 AUTH_PUBLIC_URL/이다", func(t *testing.T) {
		urls := hydra["urls"].(map[string]any)
		require.Equal(t, "https://auth.example.com/consent/logout", urls["logout"])
		require.Equal(t, "https://auth.example.com/", urls["post_logout_redirect"])
	})
	t.Run("두 파일은 다른 설정 키를 담지 않는다", func(t *testing.T) {
		require.Equal(t, []string{"courier", "dsn", "secrets", "selfservice", "serve"}, slices.Sorted(maps.Keys(kratos)))
		require.Equal(t, []string{"dsn", "secrets", "ttl", "urls"}, slices.Sorted(maps.Keys(hydra)))
	})
}

func TestConfigArgs(t *testing.T) {
	t.Run("인수가 없으면 환경 파일을 쓰지 않고 훅 클라이언트 파일은 /hook-client에 쓴다", func(t *testing.T) {
		out, err := configArgs(nil)
		require.NoError(t, err)
		require.Equal(t, environmentPaths{hookClient: "/hook-client"}, out)
	})
	t.Run("한 서비스의 경로만 주면 그 파일만 쓴다", func(t *testing.T) {
		out, err := configArgs([]string{"--hydra-environment", "/h/e.json"})
		require.NoError(t, err)
		require.Equal(t, environmentPaths{hydra: "/h/e.json", hookClient: "/hook-client"}, out)
	})
	for _, args := range [][]string{{"extra"}, {"--unknown", "x"}} {
		t.Run(strings.Join(args, " ")+"이면 오류를 반환한다", func(t *testing.T) {
			_, err := configArgs(args)
			require.Error(t, err)
		})
	}
}
