package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/envvar"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

// clearConfigEnv는 설정 생성 환경 변수와 policy 서비스 환경 변수를 모두 비운다.
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, v := range slices.Concat(envvar.Config, envvar.Policy, envvar.Consent) {
		t.Setenv(v.Name, "")
	}
}

func TestWriteConfig(t *testing.T) {
	t.Run("환경 변수가 없으면 저장소의 deploy/envoy.json과 같은 envoy.json과 빈 객체의 kratos.json을 쓴다", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		if err := writeConfig(dir); err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile("../../deploy/envoy.json")
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(dir + "/envoy.json")
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("envoy.json이 deploy/envoy.json과 다름: %v", err)
		}
		kratos, err := os.ReadFile(dir + "/kratos.json")
		if err != nil || string(kratos) != "{}\n" {
			t.Fatalf("kratos.json %q %v", kratos, err)
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != 2 {
			t.Fatalf("디렉터리의 파일 %d개", len(entries))
		}
	})
	t.Run("기존 파일이 있으면 내용을 바꾸고 권한은 0644다", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		if err := os.WriteFile(dir+"/envoy.json", []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := writeConfig(dir); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(dir + "/envoy.json")
		if err != nil || info.Mode().Perm() != 0o644 || info.Size() < 100 {
			t.Fatalf("파일 정보 %v %v", info, err)
		}
	})
}

func TestWriteConfigSettings(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"훅 설정 값이 잘못되면": {"KRATOS_HOOK_URL": "http://app/hooks"},
	} {
		t.Run(name+" 파일을 쓰지 않고 오류를 반환한다", func(t *testing.T) {
			clearConfigEnv(t)
			for k, v := range env {
				t.Setenv(k, v)
			}
			dir := t.TempDir()
			if err := writeConfig(dir); err == nil {
				t.Fatal("오류 없음")
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Fatalf("디렉터리의 파일 %d개", len(entries))
			}
		})
	}
}

func TestWriteConfigServerSettings(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"요청 제한 횟수가 숫자가 아니면":                    {"RATE_LIMIT_PER_IP": "abc"},
		"게스트 기능을 켜고 TURNSTILE_SECRET_KEY가 없으면": {"GUEST_ENABLED": "true"},
		"CLIENT_IP_HEADER가 헤더 이름이 아니면":         {"CLIENT_IP_HEADER": "x client"},
	} {
		t.Run(name+" policy 서비스와 같은 오류를 반환하고 기존 파일을 바꾸지 않는다", func(t *testing.T) {
			clearConfigEnv(t)
			for k, v := range env {
				t.Setenv(k, v)
			}
			_, want := extproc.ServerFromEnv()
			dir := t.TempDir()
			for _, f := range []string{"envoy.json", "kratos.json"} {
				if err := os.WriteFile(dir+"/"+f, []byte("old"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := writeConfig(dir); err == nil || want == nil || err.Error() != want.Error() {
				t.Fatalf("오류 %v, policy 서비스의 오류 %v", err, want)
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 2 {
				t.Fatalf("디렉터리의 파일 %d개", len(entries))
			}
			for _, f := range []string{"envoy.json", "kratos.json"} {
				if got, err := os.ReadFile(dir + "/" + f); err != nil || string(got) != "old" {
					t.Fatalf("%s %q %v", f, got, err)
				}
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
		if err := checkServiceEnv(); err != nil {
			t.Fatal(err)
		}
	})
	for _, c := range []struct {
		name, value, want string
	}{
		{"KRATOS_SECRETS_DEFAULT", "short", "KRATOS_SECRETS_DEFAULT는 16자 이상이어야 함(5자)"},
		{"KRATOS_SECRETS_COOKIE", strings.Repeat("c", 15), "KRATOS_SECRETS_COOKIE는 16자 이상이어야 함(15자)"},
		{"KRATOS_SECRETS_CIPHER", strings.Repeat("c", 31), "KRATOS_SECRETS_CIPHER는 32자여야 함(31자)"},
		{"KRATOS_SECRETS_CIPHER", strings.Repeat("c", 33), "KRATOS_SECRETS_CIPHER는 32자여야 함(33자)"},
		{"HYDRA_SECRETS_SYSTEM", "짧은비밀값", "HYDRA_SECRETS_SYSTEM는 16자 이상이어야 함(5자)"},
		{"AUTH_PUBLIC_URL", "auth.example.com", `AUTH_PUBLIC_URL가 주소가 아님: "auth.example.com"`},
		{"KRATOS_ERROR_UI_URL", "not a url", `KRATOS_ERROR_UI_URL가 주소가 아님: "not a url"`},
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
			if err := checkServiceEnv(); err == nil || err.Error() != c.want {
				t.Fatalf("오류 %v", err)
			}
		})
	}
	t.Run("값이 잘못되면 writeConfig는 파일을 쓰지 않는다", func(t *testing.T) {
		clearConfigEnv(t)
		setServiceEnv(t, map[string]string{"KRATOS_SECRETS_CIPHER": "short"})
		dir := t.TempDir()
		if err := writeConfig(dir); err == nil {
			t.Fatal("오류 없음")
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("디렉터리의 파일 %d개", len(entries))
		}
	})
}

func TestComposePassesServiceEnv(t *testing.T) {
	compose, err := os.ReadFile("../../deploy/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(compose), "\n  config:\n")
	end := strings.Index(string(compose), "\n  envoy:\n")
	if start < 0 || end < start {
		t.Fatal("deploy/compose.yaml에 config, envoy 서비스가 없음")
	}
	config := string(compose[start:end])
	for _, v := range slices.Concat(serviceEnvVars, envvar.Consent) {
		t.Run(v.Name+"를 deploy/compose.yaml의 config 서비스가 전달한다", func(t *testing.T) {
			if !strings.Contains(config, "\n      "+v.Name+": ${"+v.Name+":-") {
				t.Fatalf("config 서비스에 %s: ${%s:-...} 줄이 없음", v.Name, v.Name)
			}
		})
	}
}

func TestWriteConfigConsentUIURL(t *testing.T) {
	t.Run("CONSENT_UI_URL이 http, https 주소가 아니면 writeConfig는 파일을 쓰지 않는다", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv("CONSENT_UI_URL", "/consent")
		dir := t.TempDir()
		if err := writeConfig(dir); err == nil || !strings.Contains(err.Error(), "CONSENT_UI_URL") {
			t.Fatalf("오류 %v", err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("디렉터리의 파일 %d개", len(entries))
		}
	})
}
