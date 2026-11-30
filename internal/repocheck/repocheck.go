// Package repocheck는 모듈 전체의 테스트 파일 배치를 검사한다. 검사는 go test로 실행한다(repocheck_test.go).
//
// 소스 파일이 있는 디렉터리의 테스트 파일은 같은 패키지의 테스트이고, 이름이 같은 소스 파일(x.go ↔ x_test.go)과 짝을
// 이루며, 그 디렉터리 소스의 비공개 이름을 쓴다. 공개 API만 쓰는 테스트는 테스트 파일만 있는 디렉터리에 둔다.
package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// 규칙 이름.
const (
	ruleNoUnexported = "비공개 이름을 쓰지 않는 같은 패키지 테스트"
	ruleUnpaired     = "이름이 같은 소스 파일이 없는 같은 패키지 테스트"
	ruleExternal     = "소스 옆의 외부 패키지 테스트"
)

// violation은 규칙을 어긴 파일 하나다. File은 검사한 파일 시스템 안의 슬래시 경로다.
type violation struct {
	File    string
	Rule    string
	Message string
}

func (v violation) String() string {
	return v.File + ": " + v.Rule + ": " + v.Message
}

// check는 fsys를 모듈 루트로 보고 모든 디렉터리의 테스트 파일 배치를 검사해 경로 순서로 돌려준다. go 명령이 패키지로 보지
// 않는 디렉터리(이름이 . 이나 _로 시작하거나 testdata, vendor인 것)와 go.mod가 있는 다른 모듈은 건너뛴다.
func check(fsys fs.FS) ([]violation, error) {
	var found []violation
	err := fs.WalkDir(fsys, ".", func(dir string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if dir != "." {
			if ignoredDir(d.Name()) {
				return fs.SkipDir
			}
			if _, err := fs.Stat(fsys, path.Join(dir, "go.mod")); err == nil {
				return fs.SkipDir
			}
		}
		v, err := checkDir(fsys, dir)
		found = append(found, v...)
		return err
	})
	sort.Slice(found, func(i, j int) bool {
		if found[i].File != found[j].File {
			return found[i].File < found[j].File
		}
		return found[i].Rule < found[j].Rule
	})
	return found, err
}

func ignoredDir(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "vendor"
}

// goFile은 디렉터리 안 Go 파일 하나다. 빌드 제약과 상관없이 모두 읽는다.
type goFile struct {
	name string
	file *ast.File
}

func checkDir(fsys fs.FS, dir string) ([]violation, error) {
	fset := token.NewFileSet()
	sources, tests, err := parseDir(fsys, fset, dir)
	if err != nil || len(sources) == 0 {
		return nil, err
	}
	pkg := sources[0].file.Name.Name
	sourceFiles := map[string]bool{}
	files := []*ast.File{}
	for _, s := range sources {
		if s.file.Name.Name == pkg {
			sourceFiles[s.name] = true
			files = append(files, s.file)
		}
	}
	var internal []goFile
	var found []violation
	for _, t := range tests {
		switch t.file.Name.Name {
		case pkg:
			files = append(files, t.file)
			if !ast.IsGenerated(t.file) {
				internal = append(internal, t)
			}
		case pkg + "_test":
			if !ast.IsGenerated(t.file) {
				found = append(found, violation{path.Join(dir, t.name), ruleExternal,
					"공개 API로 검사하는 테스트는 테스트 파일만 두는 디렉터리" + suggestedDir(dir, pkg) + "로 옮기세요."})
			}
		}
	}
	uses := typeCheck(fset, pkg, files)
	for _, t := range internal {
		file := path.Join(dir, t.name)
		if pair := strings.TrimSuffix(t.name, "_test.go") + ".go"; !sourceFiles[pair] {
			found = append(found, violation{file, ruleUnpaired,
				pair + "가 없습니다. 테스트를 검사하는 소스 파일과 이름이 같은 _test.go 파일로 옮기세요."})
		}
		if !usesUnexported(fset, t.file, uses) {
			found = append(found, violation{file, ruleNoUnexported,
				"이 디렉터리 소스의 비공개 이름을 쓰지 않습니다. 공개 API로 검사하는 테스트는 테스트 파일만 두는 디렉터리" +
					suggestedDir(dir, pkg) + "로 옮기세요."})
		}
	}
	return found, nil
}

// parseDir은 dir의 Go 파일을 읽어 소스 파일과 테스트 파일로 나눈다.
func parseDir(fsys fs.FS, fset *token.FileSet, dir string) (sources, tests []goFile, err error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		name := path.Join(dir, e.Name())
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, nil, err
		}
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, err
		}
		if strings.HasSuffix(e.Name(), "_test.go") {
			tests = append(tests, goFile{e.Name(), f})
		} else {
			sources = append(sources, goFile{e.Name(), f})
		}
	}
	return sources, tests, nil
}

// suggestedDir은 공개 API 테스트를 옮길 디렉터리의 예다. main 패키지는 다른 패키지가 가져올 수 없어 예를 들지 않는다.
func suggestedDir(dir, pkg string) string {
	if pkg == "main" {
		return ""
	}
	return "(예: " + path.Join(dir, pkg+"test") + ")"
}

// typeCheck는 한 패키지의 소스와 같은 패키지 테스트를 함께 타입 검사해 이름마다 가리키는 선언을 돌려준다. 가져온 패키지는
// 내용 없이 이름만 두므로 그 패키지의 이름은 풀리지 않고, 그에 따른 오류는 무시한다. 이 패키지가 선언한 이름은 풀린다.
func typeCheck(fset *token.FileSet, pkg string, files []*ast.File) map[*ast.Ident]types.Object {
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: emptyImporter{}, Error: func(error) {}}
	_, _ = conf.Check(pkg, fset, files, info)
	return info.Uses
}

// emptyImporter는 가져오는 패키지마다 내용 없는 패키지를 돌려준다.
type emptyImporter struct{}

var majorVersion = regexp.MustCompile(`^v[0-9]+$`)

func (emptyImporter) Import(importPath string) (*types.Package, error) {
	elems := strings.Split(importPath, "/")
	name := elems[len(elems)-1]
	if len(elems) > 1 && majorVersion.MatchString(name) {
		name = elems[len(elems)-2]
	}
	p := types.NewPackage(importPath, name)
	p.MarkComplete()
	return p, nil
}

// usesUnexported는 test가 같은 디렉터리 소스 파일에서 선언한 비공개 이름(패키지 수준 이름, 필드, 메서드)을 쓰는지 답한다.
// 테스트 파일에서 선언한 이름은 세지 않는다.
func usesUnexported(fset *token.FileSet, test *ast.File, uses map[*ast.Ident]types.Object) bool {
	found := false
	ast.Inspect(test, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || found {
			return !found
		}
		obj := uses[id]
		if obj == nil || obj.Exported() || obj.Pkg() == nil || !obj.Pos().IsValid() {
			return true
		}
		if !strings.HasSuffix(fset.Position(obj.Pos()).Filename, "_test.go") {
			found = true
		}
		return !found
	})
	return found
}
