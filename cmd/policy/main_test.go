package main

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// clearConfigEnv는 설정 생성 환경 변수와 policy 서비스 환경 변수를 모두 비운다.
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, v := range append(slices.Clone(policy.ConfigEnvVars), policy.EnvVars...) {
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
	t.Run("API_TOKEN_AUDIENCE를 설정하면 kratos.json에 tokenizer template api를 쓴다", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv("AUTH_PUBLIC_URL", "https://auth.example.com")
		t.Setenv("API_TOKEN_AUDIENCE", "app-api")
		dir := t.TempDir()
		if err := writeConfig(dir); err != nil {
			t.Fatal(err)
		}
		kratos, err := os.ReadFile(dir + "/kratos.json")
		if err != nil || !bytes.Contains(kratos, []byte(`"api": {`)) || !bytes.Contains(kratos, []byte(`"ttl": "600s"`)) {
			t.Fatalf("kratos.json %s %v", kratos, err)
		}
	})
	for name, env := range map[string]map[string]string{
		"훅 설정 값이 잘못되면":      {"KRATOS_HOOK_URL": "http://app/hooks"},
		"API 토큰 설정 값이 잘못되면": {"API_TOKEN_AUDIENCE": "app-api", "AUTH_PUBLIC_URL": "https://auth.example.com", "API_TOKEN_TTL": "0s"},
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
			_, want := policy.ServerFromEnv()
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
