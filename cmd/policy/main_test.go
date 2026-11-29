package main

import (
	"bytes"
	"os"
	"testing"
)

func TestWriteConfig(t *testing.T) {
	t.Run("환경 변수가 없으면 저장소의 deploy/envoy.json과 같은 envoy.json만 쓴다", func(t *testing.T) {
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
		entries, _ := os.ReadDir(dir)
		if len(entries) != 1 {
			t.Fatalf("디렉터리의 파일 %d개", len(entries))
		}
	})
	t.Run("기존 파일이 있으면 내용을 바꾸고 권한은 0644다", func(t *testing.T) {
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
