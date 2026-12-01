// Package structcheck는 모듈의 소스 구조 규칙을 확인한다. 규칙은 Check가 한 번에 본다.
//
//   - 데이터 타입: 메서드를 선언하지 않은 패키지 수준 구조체 타입은 그 패키지의 dto.go에 둔다(checkDataTypes)
//   - 디렉터리 폭: internal/, 묶음 디렉터리(.go 파일이 없는 디렉터리), 안쪽 internal/ 디렉터리는 바로 아래 디렉터리를
//     MaxChildDirs개까지 둔다(checkWidth)
//   - 패키지 크기: 한 디렉터리의 한 패키지는 _test.go와 생성 코드 파일을 뺀 코드를 기준 줄 수까지 둔다. 기준은 보는 모든
//     패키지의 크기로 매번 셈한 중앙값 + PackageSizeDeviations × 1.4826 × MAD다. 코드 줄은 revive의 file-length-limit처럼
//     주석과 빈 줄을 빼고 센다(checkPackageSize)
//
// 보는 곳은 모듈 루트의 cmd, internal, integration, tools다. _test.go 파일, 생성 코드 표시(// Code generated ... DO NOT EDIT.)가
// 있는 파일의 타입 선언, testdata와 이름이 . 이나 _ 로 시작하는 디렉터리는 보지 않는다. 네 디렉터리 중 없는 것이 있거나,
// 읽지 못하거나 구문 분석에 실패한 파일이 있거나, 본 .go 파일이 없으면 오류다.
package structcheck

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// roots는 규칙이 보는 모듈 루트 아래 디렉터리다.
var roots = []string{"cmd", "internal", "integration", "tools"}

// scan은 fsys를 걸으며 디렉터리와 파일을 모은다.
type scan struct {
	fsys    fs.FS
	fset    *token.FileSet
	dirs    map[string]*sourceDir
	scanned int
}

// Check는 모듈 루트 fsys의 구조 규칙을 확인해 어긴 곳을 경로 순으로 돌려준다. 파일을 읽지 못하거나 구문 분석에 실패하거나
// 본 .go 파일이 없으면 err다.
func Check(fsys fs.FS) ([]Problem, error) {
	s := &scan{fsys: fsys, fset: token.NewFileSet(), dirs: map[string]*sourceDir{}}
	for _, root := range roots {
		if err := fs.WalkDir(fsys, root, s.visit); err != nil {
			return nil, fmt.Errorf("%s: %w", root, err)
		}
	}
	if s.scanned == 0 {
		return nil, errors.New("본 .go 파일이 없다")
	}
	var problems []Problem
	for _, dir := range s.dirs {
		problems = append(problems, checkDataTypes(dir)...)
	}
	problems = append(problems, checkWidth(s.dirs)...)
	problems = append(problems, checkPackageSize(s.dirs)...)
	slices.SortFunc(problems, func(a, b Problem) int { return strings.Compare(a.String(), b.String()) })
	return problems, nil
}

func (s *scan) visit(p string, d fs.DirEntry, err error) error {
	switch {
	case err != nil:
		return err
	case d.IsDir():
		return s.visitDir(p, d.Name())
	case strings.HasSuffix(p, ".go"):
		return s.visitFile(p)
	}
	return nil
}

// visitDir는 디렉터리 p를 모은다. 보지 않는 디렉터리면 그 아래로 내려가지 않는다.
func (s *scan) visitDir(p, name string) error {
	parent, hasParent := s.dirs[path.Dir(p)]
	if hasParent && skippedDir(name) {
		return fs.SkipDir
	}
	s.dirs[p] = &sourceDir{path: p}
	if hasParent {
		parent.subdirs = append(parent.subdirs, p)
	}
	return nil
}

// visitFile은 .go 파일 p를 센다. _test.go가 아니면 구문 분석하고 코드 줄 수를 세어 디렉터리에 더한다.
func (s *scan) visitFile(p string) error {
	s.scanned++
	dir := s.dirs[path.Dir(p)]
	dir.hasGo = true
	if strings.HasSuffix(p, "_test.go") {
		return nil
	}
	src, err := fs.ReadFile(s.fsys, p)
	if err != nil {
		return err
	}
	file, err := parser.ParseFile(s.fset, p, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	lines, err := codeLines(src, file)
	if err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	dir.files = append(dir.files, &parsedFile{path: p, ast: file, lines: lines})
	return nil
}

// skippedDir는 보지 않는 디렉터리 이름인지 답한다.
func skippedDir(name string) bool {
	return name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}
