package main

import (
	"bytes"
	"os"
	"testing"
)

func TestRenderMatchesDeploy(t *testing.T) {
	t.Run("생성한 설정이 저장소의 deploy/envoy.json과 같다", func(t *testing.T) {
		want, err := os.ReadFile("../../deploy/envoy.json")
		if err != nil {
			t.Fatal(err)
		}
		got, err := render()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatal("deploy/envoy.json이 생성 결과와 다르다. go run ./cmd/envoyconfig deploy/envoy.json으로 다시 만든다")
		}
	})
}
