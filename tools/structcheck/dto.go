package structcheck

import "go/ast"

// Problem은 구조 규칙을 어긴 곳 하나다. Path는 모듈 루트 기준 슬래시 경로(파일이나 디렉터리)이고, Message는 어긴 규칙과
// 고칠 방법이다.
type Problem struct {
	Path, Message string
}

// String은 "경로: 문구" 한 줄이다.
func (p Problem) String() string { return p.Path + ": " + p.Message }

// sourceDir는 디렉터리 하나다. files는 _test.go가 아닌 .go 파일을 구문 분석한 것이고, subdirs는 보는 하위 디렉터리, hasGo는
// .go 파일(_test.go 포함)이 있는지다.
type sourceDir struct {
	path    string
	files   []*parsedFile
	subdirs []string
	hasGo   bool
}

// parsedFile은 구문 분석한 파일과 그 경로, 코드 줄 수(codeLines)다.
type parsedFile struct {
	path  string
	ast   *ast.File
	lines int
}

// packageSize는 디렉터리 dir의 패키지 name 하나의 코드 줄 수다. shared는 그 디렉터리에 패키지가 둘 이상인지다.
type packageSize struct {
	dir, name string
	lines     int
	shared    bool
}

// typeDecl은 패키지 수준 타입 선언 하나와 그 선언이 있는 파일이다.
type typeDecl struct {
	file *parsedFile
	spec *ast.TypeSpec
}
