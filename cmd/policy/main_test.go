package main

import (
	"bytes"
	"os"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// clearConfigEnv는 설정 생성 환경 변수를 모두 비운다.
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, v := range policy.ConfigEnvVars {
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
	t.Run("설정 값이 잘못되면 파일을 쓰지 않고 오류를 반환한다", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv("KRATOS_HOOK_URL", "http://app/hooks")
		dir := t.TempDir()
		if err := writeConfig(dir); err == nil {
			t.Fatal("오류 없음")
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("디렉터리의 파일 %d개", len(entries))
		}
	})
}
