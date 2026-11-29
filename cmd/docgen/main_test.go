package main

import (
	"bytes"
	"os"
	"slices"
	"testing"
)

func TestRenderMatchesDocs(t *testing.T) {
	t.Run("생성한 표가 저장소의 docs/_generated와 같다", func(t *testing.T) {
		entries, err := os.ReadDir("../../docs/_generated")
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		got := render()
		var want []string
		for name, content := range got {
			want = append(want, name)
			committed, err := os.ReadFile("../../docs/_generated/" + name)
			if err != nil || !bytes.Equal(committed, content) {
				t.Errorf("docs/_generated/%s가 생성 결과와 다르다. go run ./cmd/docgen docs/_generated로 다시 만든다", name)
			}
		}
		slices.Sort(want)
		if !slices.Equal(names, want) {
			t.Errorf("docs/_generated의 파일 %v가 생성 결과 %v와 다르다", names, want)
		}
	})
}
