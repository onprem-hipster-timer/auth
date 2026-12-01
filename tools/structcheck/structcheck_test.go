package structcheck_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/tools/structcheck"
)

// fixture는 cmd, internal, integration, tools가 모두 있는 모듈 루트에 files(경로 → 내용)를 더한 것이다. cmd 아래 코드 100줄
// 패키지 20개가 패키지 크기 기준을 100줄로 둔다.
func fixture(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{
		"cmd/tool/main.go":             {Data: []byte("package main\n\nfunc main() {}\n")},
		"integration/flow_test.go":     {Data: []byte("package integration\n")},
		"internal/base/base.go":        {Data: []byte("package base\n")},
		"internal/other/other.go":      {Data: []byte("package other\n")},
		"internal/other/other_test.go": {Data: []byte("package other\n\ntype fake struct{}\n")},
		"tools/check/check.go":         {Data: []byte("package check\n")},
	}
	for i := range 20 {
		name := fmt.Sprintf("pad%d", i)
		fsys["cmd/"+name+"/"+name+".go"] = &fstest.MapFile{Data: []byte(source(name, 100))}
	}
	for name, data := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return fsys
}

// problems는 fsys의 구조 규칙 위반을 "경로: 문구" 줄로 돌려준다. 오류면 테스트가 실패한다.
func problems(t *testing.T, fsys fs.FS) []string {
	t.Helper()
	found, err := structcheck.Check(fsys)
	require.NoError(t, err)
	lines := []string{}
	for _, p := range found {
		lines = append(lines, p.String())
	}
	return lines
}

func TestRepository(t *testing.T) {
	t.Run("저장소의 cmd, internal, integration, tools는 구조 규칙을 지킨다", func(t *testing.T) {
		assert.Empty(t, problems(t, os.DirFS("../..")))
	})
}

// failingFS는 name을 열면 err를 돌려주는 fs.FS다.
type failingFS struct {
	fstest.MapFS
	name string
	err  error
}

func (f failingFS) Open(name string) (fs.File, error) {
	if name == f.name {
		return nil, f.err
	}
	return f.MapFS.Open(name)
}

func (f failingFS) ReadFile(name string) ([]byte, error) {
	if name == f.name {
		return nil, f.err
	}
	return f.MapFS.ReadFile(name)
}

func TestCheckFailsClosed(t *testing.T) {
	t.Run("구문 분석에 실패한 파일이 있으면 오류다", func(t *testing.T) {
		_, err := structcheck.Check(fixture(map[string]string{"internal/base/broken.go": "package base\n\ntype T struct {"}))
		require.Error(t, err)
	})
	t.Run("읽지 못한 파일이 있으면 오류다", func(t *testing.T) {
		denied := errors.New("읽기 거부")
		_, err := structcheck.Check(failingFS{MapFS: fixture(nil), name: "internal/base/base.go", err: denied})
		require.ErrorIs(t, err, denied)
	})
	t.Run("본 .go 파일이 없으면 오류다", func(t *testing.T) {
		_, err := structcheck.Check(fstest.MapFS{
			"cmd/README": {}, "internal/README": {}, "integration/README": {}, "tools/README": {},
		})
		require.Error(t, err)
	})
	for _, file := range []string{"integration/flow_test.go", "tools/check/check.go"} {
		t.Run("cmd, internal, integration, tools 중 없는 디렉터리가 있으면 오류다("+file+")", func(t *testing.T) {
			fsys := fixture(nil)
			delete(fsys, file)
			_, err := structcheck.Check(fsys)
			require.Error(t, err)
		})
	}
}
