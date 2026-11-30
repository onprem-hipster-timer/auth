package structcheck_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/structcheck"
)

// packagesUnder는 dir 바로 아래에 패키지 디렉터리 n개를 두는 파일이다. 이름은 p0부터다.
func packagesUnder(dir string, n int, files map[string]string) map[string]string {
	if files == nil {
		files = map[string]string{}
	}
	for i := range n {
		name := fmt.Sprintf("p%d", i)
		files[dir+"/"+name+"/"+name+".go"] = "package " + name + "\n"
	}
	return files
}

// widthProblem은 dir의 바로 아래 디렉터리가 9개일 때의 위반 줄이다.
func widthProblem(dir string) string {
	return dir + "/: 바로 아래 디렉터리가 9개로 8개를 넘는다. 하위 패키지를 묶거나 줄인다"
}

func TestCheckWidth(t *testing.T) {
	t.Run("상한은 8개다", func(t *testing.T) {
		assert.Equal(t, 8, structcheck.MaxChildDirs)
	})
	t.Run("묶음 디렉터리 아래 8개는 넘기지 않는다", func(t *testing.T) {
		assert.Empty(t, problems(t, fixture(packagesUnder("internal/group", 8, nil))))
	})
	t.Run("묶음 디렉터리 아래 9개는 위반이다", func(t *testing.T) {
		assert.Equal(t, []string{widthProblem("internal/group")}, problems(t, fixture(packagesUnder("internal/group", 9, nil))))
	})
	t.Run("internal 아래 9개는 위반이다", func(t *testing.T) {
		// fixture가 base, other를 두므로 7개를 더하면 9개다
		assert.Equal(t, []string{widthProblem("internal")}, problems(t, fixture(packagesUnder("internal", 7, nil))))
	})
	t.Run("internal 아래 8개는 넘기지 않는다", func(t *testing.T) {
		assert.Empty(t, problems(t, fixture(packagesUnder("internal", 6, nil))))
	})
	t.Run("패키지 안쪽 internal 아래 9개는 위반이다", func(t *testing.T) {
		files := packagesUnder("internal/base/internal", 9, nil)
		assert.Equal(t, []string{widthProblem("internal/base/internal")}, problems(t, fixture(files)))
	})
	t.Run("묶음 디렉터리 안 묶음 디렉터리 아래 9개도 위반이다", func(t *testing.T) {
		files := packagesUnder("internal/group/inner", 9, packagesUnder("internal/group", 1, nil))
		assert.Equal(t, []string{widthProblem("internal/group/inner")}, problems(t, fixture(files)))
	})
	t.Run("테스트 파일만 있는 디렉터리는 묶음 디렉터리가 아니다", func(t *testing.T) {
		files := packagesUnder("internal/suite", 9, map[string]string{"internal/suite/suite_test.go": "package suite\n"})
		assert.Empty(t, problems(t, fixture(files)))
	})
	t.Run("패키지 디렉터리 바로 아래 디렉터리 수는 보지 않는다", func(t *testing.T) {
		assert.Empty(t, problems(t, fixture(packagesUnder("internal/base", 9, nil))))
	})
	t.Run("testdata와 . 이나 _ 로 시작하는 디렉터리는 세지 않는다", func(t *testing.T) {
		files := packagesUnder("internal/group", 8, map[string]string{
			"internal/group/testdata/a.go": "package fixture\n",
			"internal/group/.cache/a.go":   "package fixture\n",
			"internal/group/_old/a.go":     "package fixture\n",
		})
		assert.Empty(t, problems(t, fixture(files)))
	})
	t.Run("cmd 아래는 보지 않는다", func(t *testing.T) {
		assert.Empty(t, problems(t, fixture(packagesUnder("cmd", 9, nil))))
	})
}
