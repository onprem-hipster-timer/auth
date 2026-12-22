package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

// clearConfigEnv는 config가 읽는 환경 변수를 필수 값(requiredEnv) 밖에는 모두 비우고, 운영자 설정 파일 자리를 파일이 없는 경로로 바꾼다.
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, v := range slices.Concat(envvar.Config, envvar.Policy, envvar.Consent, serviceEnvVars, envvar.Removed) {
		t.Setenv(v.Name, requiredEnv[v.Name])
	}
	setOperatorFiles(t, "", "")
}

func TestWriteConfig(t *testing.T) {
	t.Run("필수 값만 있으면 저장소의 deploy/envoy.json과 같은 envoy.json과 Kratos, Hydra 추가 설정, Smokescreen 설정만 쓴다", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		require.NoError(t, writeConfig(dir, environmentPaths{}))
		want, err := os.ReadFile("../../deploy/envoy.json")
		require.NoError(t, err)
		got, err := os.ReadFile(dir + "/envoy.json")
		require.NoError(t, err)
		require.Equal(t, want, got, "envoy.json이 deploy/envoy.json과 다름")
		wantKratos, err := kratosconfig.Render(kratosconfig.Hooks{SchemaID: envvar.GuestSchemaID.Default})
		require.NoError(t, err)
		wantHydra, err := hydraconfig.Render(consent.ClaimNames, nil)
		require.NoError(t, err)
		for name, want := range map[string][]byte{"kratos.json": wantKratos, "hydra.json": wantHydra} {
			got, err := os.ReadFile(dir + "/" + name)
			require.NoError(t, err)
			require.Equal(t, string(want), string(got), name)
		}
		entries, _ := os.ReadDir(dir)
		require.Len(t, entries, 4)
	})
	t.Run("hydra.json은 인가 서비스가 토큰에 넣는 클레임 이름(consent.ClaimNames)을 같은 순서로 최상위에 허용한다", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		require.NoError(t, writeConfig(dir, environmentPaths{}))
		got, err := os.ReadFile(dir + "/hydra.json")
		require.NoError(t, err)
		var hydra struct {
			OAuth2 struct {
				AllowedTopLevelClaims []string `json:"allowed_top_level_claims"`
			} `json:"oauth2"`
		}
		require.NoError(t, json.Unmarshal(got, &hydra))
		require.Equal(t, consent.ClaimNames, hydra.OAuth2.AllowedTopLevelClaims)
	})
	t.Run("기존 파일이 있으면 내용을 바꾸고 권한은 0644다", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(dir+"/envoy.json", []byte("old"), 0o600))
		require.NoError(t, writeConfig(dir, environmentPaths{}))
		info, err := os.Stat(dir + "/envoy.json")
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o644), info.Mode().Perm())
		require.GreaterOrEqual(t, info.Size(), int64(100))
	})
}

func TestWriteConfigSettings(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"훅 주소만 있고 훅 토큰의 aud가 없으면":                {"KRATOS_HOOK_URL": "http://app/hooks"},
		"지원하지 않는 KRATOS_HOOK_AUTHORIZATION이 있으면": {"KRATOS_HOOK_AUTHORIZATION": "Bearer k"},
		"TRUSTED_PROXY_HOPS가 정수가 아니면":            {"TRUSTED_PROXY_HOPS": "abc"},
		"RATE_LIMIT_PER_IP가 숫자가 아니면":             {"RATE_LIMIT_PER_IP": "abc"},
		"HEALTH_READY_TIMEOUT가 30초보다 길면":         {"HEALTH_READY_TIMEOUT": "31s"},
	} {
		t.Run(name+" 파일을 쓰지 않고 오류를 반환한다", func(t *testing.T) {
			clearConfigEnv(t)
			for k, v := range env {
				t.Setenv(k, v)
			}
			dir := t.TempDir()
			require.Error(t, writeConfig(dir, environmentPaths{}))
			entries, _ := os.ReadDir(dir)
			require.Empty(t, entries)
		})
	}
}

func TestWriteConfigServerSettings(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"요청 제한 사용 여부를 읽을 수 없으면":                {"RATE_LIMIT_ENABLED": "yes"},
		"게스트 기능을 켜고 TURNSTILE_SECRET_KEY가 없으면": {"GUEST_ENABLED": "true"},
	} {
		t.Run(name+" policy 서비스와 같은 오류를 반환하고 기존 파일을 바꾸지 않는다", func(t *testing.T) {
			clearConfigEnv(t)
			for k, v := range env {
				t.Setenv(k, v)
			}
			_, want := extproc.ServerFromEnv()
			dir := t.TempDir()
			for _, f := range []string{"envoy.json", "kratos.json", "hydra.json"} {
				require.NoError(t, os.WriteFile(dir+"/"+f, []byte("old"), 0o644))
			}
			err := writeConfig(dir, environmentPaths{})
			require.Error(t, err)
			require.Error(t, want, "policy 서비스의 오류")
			require.Equal(t, want.Error(), err.Error())
			entries, _ := os.ReadDir(dir)
			require.Len(t, entries, 3)
			for _, f := range []string{"envoy.json", "kratos.json", "hydra.json"} {
				got, err := os.ReadFile(dir + "/" + f)
				require.NoError(t, err, f)
				require.Equal(t, "old", string(got), f)
			}
		})
	}
}

func TestCheckServiceEnv(t *testing.T) {
	valid := map[string]string{
		"KRATOS_SECRETS_DEFAULT": "default-secret-16", "KRATOS_SECRETS_COOKIE": strings.Repeat("값", 16),
		"KRATOS_SECRETS_CIPHER": strings.Repeat("c", 32), "HYDRA_SECRETS_SYSTEM": "system-secret-016",
		"KRATOS_SMTP_URI": "smtps://user:pw@smtp.example.com:465/", "AUTH_PUBLIC_URL": "https://auth.example.com",
		"KRATOS_LOGIN_UI_URL": "https://app.example.com/login", "ACCESS_TOKEN_TTL": "1h30m", "REFRESH_TOKEN_TTL": "720h",
		"DATABASE_URL": "postgres://user:pw@db:5432", "DATABASE_OPTIONS": "sslmode=require", "KRATOS_DATABASE": "kratos", "HYDRA_DATABASE": "hydra",
	}
	setServiceEnv := func(t *testing.T, change map[string]string) {
		t.Helper()
		for _, v := range serviceEnvVars {
			t.Setenv(v.Name, valid[v.Name])
		}
		for k, v := range change {
			t.Setenv(k, v)
		}
	}
	t.Run("값이 맞거나 비어 있으면 오류가 없다", func(t *testing.T) {
		setServiceEnv(t, nil)
		require.NoError(t, checkServiceEnv())
	})
	for _, c := range []struct {
		name, value, want string
	}{
		{"KRATOS_SECRETS_DEFAULT", "short", "KRATOS_SECRETS_DEFAULT는 16자 이상이어야 함(5자)"},
		{"KRATOS_SECRETS_COOKIE", strings.Repeat("c", 15), "KRATOS_SECRETS_COOKIE는 16자 이상이어야 함(15자)"},
		{"KRATOS_SECRETS_CIPHER", strings.Repeat("c", 31), "KRATOS_SECRETS_CIPHER는 32자여야 함(31자)"},
		{"KRATOS_SECRETS_CIPHER", strings.Repeat("c", 33), "KRATOS_SECRETS_CIPHER는 32자여야 함(33자)"},
		{"HYDRA_SECRETS_SYSTEM", "짧은비밀값", "HYDRA_SECRETS_SYSTEM는 16자 이상이어야 함(5자)"},
		{"AUTH_PUBLIC_URL", "auth.example.com", "AUTH_PUBLIC_URL가 주소가 아님"},
		{"KRATOS_ERROR_UI_URL", "not a url", "KRATOS_ERROR_UI_URL가 주소가 아님"},
		{"KRATOS_LOGIN_UI_URL", "https://user:s3cret@app example.com/", "KRATOS_LOGIN_UI_URL가 주소가 아님"},
		{"KRATOS_SMTP_URI", "user:pw@smtp.example.com", "KRATOS_SMTP_URI가 smtp:// 또는 smtps://로 시작하지 않음"},
		{"ACCESS_TOKEN_TTL", "10", `ACCESS_TOKEN_TTL가 기간이 아님(예: 10m, 720h): "10"`},
		{"ACCESS_TOKEN_TTL", "1.5h", `ACCESS_TOKEN_TTL가 기간이 아님(예: 10m, 720h): "1.5h"`},
		{"ACCESS_TOKEN_TTL", "-10m", `ACCESS_TOKEN_TTL가 기간이 아님(예: 10m, 720h): "-10m"`},
		{"REFRESH_TOKEN_TTL", "30d", `REFRESH_TOKEN_TTL가 기간이 아님(예: 10m, 720h): "30d"`},
		{"REFRESH_TOKEN_TTL", "9999999999h", `REFRESH_TOKEN_TTL가 기간이 아님(예: 10m, 720h): "9999999999h"`},
		{"ACCESS_TOKEN_TTL", "0s", `ACCESS_TOKEN_TTL는 0보다 길어야 함: "0s"`},
		{"REFRESH_TOKEN_TTL", "0h0m", `REFRESH_TOKEN_TTL는 0보다 길어야 함: "0h0m"`},
	} {
		t.Run(c.name+"="+c.value+"이면 값을 담지 않은 이유를 반환한다", func(t *testing.T) {
			setServiceEnv(t, map[string]string{c.name: c.value})
			err := checkServiceEnv()
			require.Error(t, err)
			require.Equal(t, c.want, err.Error())
		})
	}
	t.Run("값이 잘못되면 writeConfig는 파일을 쓰지 않는다", func(t *testing.T) {
		clearConfigEnv(t)
		setServiceEnv(t, map[string]string{"KRATOS_SECRETS_CIPHER": "short"})
		dir := t.TempDir()
		require.Error(t, writeConfig(dir, environmentPaths{}))
		entries, _ := os.ReadDir(dir)
		require.Empty(t, entries)
	})
}

func TestComposePassesServiceEnv(t *testing.T) {
	compose, err := os.ReadFile("../../deploy/compose.yaml")
	require.NoError(t, err)
	start := strings.Index(string(compose), "\n  config:\n")
	end := strings.Index(string(compose), "\n  envoy:\n")
	require.GreaterOrEqual(t, start, 0, "deploy/compose.yaml에 config 서비스가 없음")
	require.GreaterOrEqual(t, end, start, "deploy/compose.yaml에 config 다음 envoy 서비스가 없음")
	config := string(compose[start:end])
	for _, v := range slices.Concat(serviceEnvVars, envvar.Consent) {
		t.Run(v.Name+"를 deploy/compose.yaml의 config 서비스가 전달한다", func(t *testing.T) {
			require.Contains(t, config, "\n      "+v.Name+": ${"+v.Name+":-", "config 서비스에 %s: ${%s:-...} 줄이 없음", v.Name, v.Name)
		})
	}
}

func TestWriteConfigConsentUIURL(t *testing.T) {
	t.Run("CONSENT_UI_URL이 http, https 주소가 아니면 writeConfig는 파일을 쓰지 않는다", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv("CONSENT_UI_URL", "/consent")
		dir := t.TempDir()
		err := writeConfig(dir, environmentPaths{})
		require.Error(t, err)
		require.Contains(t, err.Error(), "CONSENT_UI_URL")
		entries, _ := os.ReadDir(dir)
		require.Empty(t, entries)
	})
}
