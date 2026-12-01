package main

import (
	"os"
	"slices"
	"testing"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/structure"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderMatchesDocs(t *testing.T) {
	t.Run("생성한 표가 저장소의 docs/_generated와 같다", func(t *testing.T) {
		entries, err := os.ReadDir("../../docs/_generated")
		require.NoError(t, err)
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		got, err := render(os.DirFS("../.."))
		require.NoError(t, err)
		var want []string
		for name, content := range got {
			want = append(want, name)
			committed, err := os.ReadFile("../../docs/_generated/" + name)
			msg := "docs/_generated/" + name + "가 생성 결과와 다르다. go run ./cmd/docgen docs/_generated로 다시 만든다"
			assert.NoError(t, err, msg)
			assert.Equal(t, content, committed, msg)
		}
		slices.Sort(want)
		assert.Equal(t, want, names, "docs/_generated의 파일이 생성 결과와 다르다")
	})
}

func TestStructureReviewed(t *testing.T) {
	t.Run("docs/contribute/structure.md의 structure-reviewed 값이 현재 저장소 구조의 지문과 같다", func(t *testing.T) {
		page, err := os.ReadFile("../../docs/contribute/structure.md")
		require.NoError(t, err)
		committed, err := os.ReadFile("../../docs/_generated/structure-fingerprint.md")
		require.NoError(t, err)
		pkgs, err := structure.GoList(t.Context(), os.DirFS("../.."))
		require.NoError(t, err)
		require.NoError(t, structure.CheckReviewed(string(page), string(committed), pkgs))
	})
}
