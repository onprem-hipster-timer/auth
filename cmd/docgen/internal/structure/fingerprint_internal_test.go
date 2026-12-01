package structure

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withPackages는 fakePackages에서 경로가 drop인 패키지를 빼고 add를 더한 것이다.
func withPackages(drop string, add ...Package) []Package {
	out := slices.DeleteFunc(slices.Clone(fakePackages), func(p Package) bool { return p.Path == drop })
	return append(out, add...)
}

func TestInputs(t *testing.T) {
	t.Run("패키지 경로와 앞 두 단계가 다른 패키지 사이 import를 정렬해 한 번씩 적고 앞 두 단계가 같은 import는 적지 않는다", func(t *testing.T) {
		got := Inputs([]Package{
			{Path: "internal/policy", Imports: []string{"internal/policy/internal/submission", "internal/apierror"}},
			{Path: "cmd/policy", Imports: []string{"internal/policy", "internal/policy/internal/submission"}},
			{Path: "cmd/docgen/internal/structure", Imports: []string{"cmd/docgen/internal/docformat", "internal/policy"}},
			{Path: "internal/policy/internal/submission", Imports: []string{"internal/apierror"}},
		})
		require.Equal(t, []string{
			"import cmd/docgen → internal/policy",
			"import cmd/policy → internal/policy",
			"import internal/policy → internal/apierror",
			"package cmd/docgen/internal/structure",
			"package cmd/policy",
			"package internal/policy",
			"package internal/policy/internal/submission",
		}, got)
	})
}

func TestFingerprint(t *testing.T) {
	base := Fingerprint(Inputs(fakePackages))
	t.Run("값은 16진수 12자리다", func(t *testing.T) {
		require.Regexp(t, `^[0-9a-f]{12}$`, base)
	})
	t.Run("패키지와 import의 순서가 달라도 값이 같다", func(t *testing.T) {
		reversed := slices.Clone(fakePackages)
		slices.Reverse(reversed)
		for i, p := range reversed {
			imps := slices.Clone(p.Imports)
			slices.Reverse(imps)
			reversed[i].Imports = imps
		}
		assert.Equal(t, base, Fingerprint(Inputs(reversed)))
	})
	t.Run("같은 묶음 안의 패키지 사이 import가 바뀌어도 값이 같다", func(t *testing.T) {
		pkgs := withPackages("internal/consent", Package{Path: "internal/consent", Imports: []string{}})
		assert.Equal(t, base, Fingerprint(Inputs(pkgs)))
	})
	t.Run("이미 import가 있는 두 묶음 사이에 패키지 import가 늘어도 값이 같다", func(t *testing.T) {
		pkgs := withPackages("internal/consent", Package{Path: "internal/consent", Imports: []string{"internal/ory/whoami"}})
		assert.Equal(t, base, Fingerprint(Inputs(pkgs)))
	})
	t.Run("go list의 파일 목록이 달라도 값이 같다", func(t *testing.T) {
		a, err := decodePackages(strings.NewReader(`{"ImportPath": "m/internal/a", "GoFiles": ["a.go"]}
{"ImportPath": "m/internal/b", "GoFiles": ["b.go"], "Imports": ["m/internal/a"]}`), "m")
		require.NoError(t, err)
		b, err := decodePackages(strings.NewReader(`{"ImportPath": "m/internal/b", "GoFiles": ["b.go", "c.go"], "Imports": ["m/internal/a"]}
{"ImportPath": "m/internal/a", "GoFiles": ["a.go", "a_more.go"]}`), "m")
		require.NoError(t, err)
		assert.Equal(t, Fingerprint(Inputs(a)), Fingerprint(Inputs(b)))
	})
	t.Run("패키지를 더하면 값이 바뀐다", func(t *testing.T) {
		pkgs := append(slices.Clone(fakePackages), Package{Path: "internal/ory/kratosapi", Imports: []string{}})
		assert.NotEqual(t, base, Fingerprint(Inputs(pkgs)))
	})
	t.Run("패키지를 빼면 값이 바뀐다", func(t *testing.T) {
		assert.NotEqual(t, base, Fingerprint(Inputs(withPackages("internal/apierror"))))
	})
	t.Run("패키지를 다른 경로로 옮기면 값이 바뀐다", func(t *testing.T) {
		pkgs := withPackages("internal/adapter/outbound", Package{Path: "internal/adapter/http", Imports: []string{}})
		assert.NotEqual(t, base, Fingerprint(Inputs(pkgs)))
	})
	t.Run("묶음 사이 import가 새로 생기면 값이 바뀐다", func(t *testing.T) {
		pkgs := withPackages("internal/extproc", Package{Path: "internal/extproc", Imports: []string{"internal/policy", "internal/consent"}})
		assert.NotEqual(t, base, Fingerprint(Inputs(pkgs)))
	})
	t.Run("묶음 사이 import가 없어지면 값이 바뀐다", func(t *testing.T) {
		pkgs := withPackages("internal/extproc", Package{Path: "internal/extproc", Imports: []string{}})
		assert.NotEqual(t, base, Fingerprint(Inputs(pkgs)))
	})
}

func TestFingerprintDoc(t *testing.T) {
	t.Run("값과 입력 줄을 적고 그 입력 줄을 다시 읽으면 같은 값이다", func(t *testing.T) {
		doc := FingerprintDoc(fakePackages)
		fp := Fingerprint(Inputs(fakePackages))
		require.Contains(t, doc, "docs/contribute/structure.md의 structure-reviewed에 쓰는 값: "+fp+"\n")
		require.Equal(t, Inputs(fakePackages), ParseInputs(doc))
	})
}
