package structure

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodePackages(t *testing.T) {
	t.Run("모듈 안 패키지와 테스트 파일이 아닌 모듈 안 import만 경로 순으로 읽는다", func(t *testing.T) {
		out := `{"ImportPath": "example.com/m/internal/b", "Imports": ["fmt", "example.com/m/internal/c", "example.com/m/internal/a"],
  "TestImports": ["example.com/m/internal/t"], "XTestImports": ["example.com/m/internal/x"]}
{"ImportPath": "example.com/m/internal/a"}
{"ImportPath": "example.com/other/p", "Imports": ["example.com/m/internal/a"]}
`
		got, err := decodePackages(strings.NewReader(out), "example.com/m")
		require.NoError(t, err)
		require.Equal(t, []Package{
			{Path: "internal/a", Imports: []string{}},
			{Path: "internal/b", Imports: []string{"internal/a", "internal/c"}},
		}, got)
	})
	t.Run("JSON이 깨지면 오류다", func(t *testing.T) {
		_, err := decodePackages(strings.NewReader(`{"ImportPath": `), "example.com/m")
		assert.Error(t, err)
	})
}

// section은 doc에서 <!-- packages:name:start -->와 end 사이의 내용이다.
func section(t *testing.T, doc, name string) string {
	t.Helper()
	_, rest, ok := strings.Cut(doc, "<!-- packages:"+name+":start -->\n\n")
	require.True(t, ok, "%s 시작 표시가 없음", name)
	body, _, ok := strings.Cut(rest, "\n<!-- packages:"+name+":end -->\n")
	require.True(t, ok, "%s 끝 표시가 없음", name)
	return body
}

// fakePackages는 사용 표의 행과 열 묶음에 패키지를 둔 모듈이다. tools에는 패키지가 없다.
var fakePackages = []Package{
	{Path: "cmd/policy", Imports: []string{"internal/config/layout", "internal/extproc"}},
	{Path: "internal/adapter/outbound", Imports: []string{}},
	{Path: "internal/apierror", Imports: []string{}},
	{Path: "internal/config/layout", Imports: []string{}},
	{Path: "internal/consent", Imports: []string{"internal/consent/internal/hydra"}},
	{Path: "internal/consent/internal/hydra", Imports: []string{"internal/ory/hydraapi"}},
	{Path: "internal/extproc", Imports: []string{"internal/policy"}},
	{Path: "internal/ory/hydraapi", Imports: []string{}},
	{Path: "internal/ory/whoami", Imports: []string{"internal/adapter/outbound", "internal/ory/hydraapi"}},
	{Path: "internal/policy", Imports: []string{"internal/apierror"}},
}

func TestPackagesDoc(t *testing.T) {
	doc, err := PackagesDoc(fakePackages)
	require.NoError(t, err)
	t.Run("묶음마다 그 묶음의 패키지를 적고 안쪽 internal/ 패키지는 바깥 패키지의 묶음에 둔다", func(t *testing.T) {
		require.Equal(t, "| 패키지 |\n| --- |\n| `internal/consent` |\n| `internal/consent/internal/hydra` |\n", section(t, doc, "internal/consent"))
		require.Equal(t, "| 패키지 |\n| --- |\n| `cmd/policy` |\n", section(t, doc, "cmd"))
	})
	t.Run("패키지가 없는 묶음도 구역을 두고 패키지가 없다고 적는다", func(t *testing.T) {
		require.Equal(t, "패키지 없음\n", section(t, doc, "tools"))
	})
	t.Run("안쪽 internal/ 패키지의 import는 바깥 패키지의 사용으로 표시하고 다른 서비스 묶음을 거친 import는 표시하지 않는다", func(t *testing.T) {
		want := "| 사용하는 쪽 | `internal/apierror` | `internal/ory/` | `internal/adapter/` | `internal/config/` |\n" +
			"| --- | :---: | :---: | :---: | :---: |\n" +
			"| `cmd/policy` |  |  |  | ● |\n" +
			"| `internal/extproc` |  |  |  |  |\n" +
			"| `internal/policy` | ● |  |  |  |\n" +
			"| `internal/consent` |  | ● |  |  |\n" +
			"| `internal/clientid` |  |  |  |  |\n"
		require.Equal(t, want, section(t, doc, "usage"))
	})
	t.Run("공용 묶음끼리의 import만 적고 같은 묶음 안의 import는 적지 않는다", func(t *testing.T) {
		require.Equal(t, "- `internal/ory/whoami` → `internal/adapter/outbound`\n", section(t, doc, "shared-imports"))
	})
	t.Run("공용 묶음끼리 import가 없으면 없다고 적는다", func(t *testing.T) {
		doc, err := PackagesDoc(fakePackages[:3])
		require.NoError(t, err)
		require.Equal(t, "없음\n", section(t, doc, "shared-imports"))
	})
	t.Run("사용 표의 행에도 열에도 없는 internal/ 묶음이 있으면 묶음 이름을 적은 오류다", func(t *testing.T) {
		_, err := PackagesDoc(append([]Package{{Path: "internal/cache/store", Imports: []string{}}}, fakePackages...))
		require.EqualError(t, err, "internal/cache가 사용 표(usageRows, usageColumns)에 없음")
	})
}
