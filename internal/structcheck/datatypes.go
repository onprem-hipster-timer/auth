package structcheck

import (
	"go/ast"
	"go/token"
	"path"
)

// dtoFile은 메서드 없는 구조체 타입을 두는 파일 이름이다.
const dtoFile = "dto.go"

// checkDataTypes는 dir의 패키지마다 메서드를 선언하지 않은 구조체 타입이 dto.go 밖에 있으면 어긴 곳으로 돌려준다.
//
// 같은 디렉터리의 같은 패키지 이름을 한 패키지로 본다(빌드 태그와 상관없이 모든 파일). 메서드는 생성 코드 파일의 것도 센다.
// 별칭(type A = B)의 메서드는 별칭이 가리키는 패키지 안 타입의 메서드다.
func checkDataTypes(dir *sourceDir) []Problem {
	packages := map[string][]*parsedFile{}
	for _, f := range dir.files {
		packages[f.ast.Name.Name] = append(packages[f.ast.Name.Name], f)
	}
	var problems []Problem
	for _, files := range packages {
		problems = append(problems, checkPackage(files)...)
	}
	return problems
}

// checkPackage는 한 패키지의 파일 files에서 dto.go 밖에 있는 메서드 없는 구조체 타입을 찾는다.
func checkPackage(files []*parsedFile) []Problem {
	decls, methods := collect(files)
	var problems []Problem
	for name, decl := range decls {
		base := path.Base(decl.file.path)
		if base == dtoFile || ast.IsGenerated(decl.file.ast) {
			continue
		}
		if methods[aliasTarget(decls, name)] > 0 || !structLike(decls, decl.spec, map[string]bool{}) {
			continue
		}
		problems = append(problems, Problem{Path: decl.file.path,
			Message: "메서드가 없는 구조체 타입(" + name + ")은 같은 패키지의 " + dtoFile + "로 옮긴다"})
	}
	return problems
}

// collect는 files의 패키지 수준 타입 선언과, 받는 타입 이름마다 선언한 메서드 수다. 별칭에 선언한 메서드는 별칭이 가리키는
// 타입의 메서드로 센다.
func collect(files []*parsedFile) (map[string]typeDecl, map[string]int) {
	decls := map[string]typeDecl{}
	methods := map[string]int{}
	for _, f := range files {
		for _, d := range f.ast.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok {
				if name, ok := receiverName(fn); ok {
					methods[name]++
				}
				continue
			}
			if gen, ok := d.(*ast.GenDecl); ok && gen.Tok == token.TYPE {
				for _, spec := range gen.Specs {
					ts := spec.(*ast.TypeSpec)
					decls[ts.Name.Name] = typeDecl{file: f, spec: ts}
				}
			}
		}
	}
	for name, n := range methods {
		if target := aliasTarget(decls, name); target != name {
			methods[target] += n
		}
	}
	return decls, methods
}

// receiverName은 메서드 d의 받는 타입 이름이다. 포인터, 괄호, 타입 매개변수를 벗긴다. 함수면 ok가 false다.
func receiverName(d *ast.FuncDecl) (string, bool) {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return "", false
	}
	expr := d.Recv.List[0].Type
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name, true
		default:
			return "", false
		}
	}
}

// aliasTarget은 별칭 name을 따라가 닿는 패키지 안 타입 이름이다. 별칭이 아니거나 패키지 밖 타입을 가리키면 name이다.
func aliasTarget(decls map[string]typeDecl, name string) string {
	seen := map[string]bool{}
	for !seen[name] {
		seen[name] = true
		decl, ok := decls[name]
		if !ok || !decl.spec.Assign.IsValid() {
			return name
		}
		ident, ok := unwrap(decl.spec.Type).(*ast.Ident)
		if !ok || decls[ident.Name].spec == nil {
			return name
		}
		name = ident.Name
	}
	return name
}

// structLike는 spec이 구조체 타입이거나 구조체일 수 있는 타입인지 답한다. 패키지 안 이름은 따라가 보고, 다른 패키지의 타입
// (pkg.T)과 알 수 없는 이름은 구조체일 수 있다고 본다. 미리 선언된 이름, 포인터, 슬라이스, 배열, 맵, 채널, 함수, 인터페이스는
// 구조체가 아니다.
func structLike(decls map[string]typeDecl, spec *ast.TypeSpec, seen map[string]bool) bool {
	if seen[spec.Name.Name] {
		return false
	}
	seen[spec.Name.Name] = true
	switch t := unwrap(spec.Type).(type) {
	case *ast.StructType, *ast.SelectorExpr:
		return true
	case *ast.Ident:
		if local, ok := decls[t.Name]; ok {
			return structLike(decls, local.spec, seen)
		}
		return !predeclared[t.Name] && !typeParam(spec, t.Name)
	}
	return false
}

// unwrap은 괄호와 타입 인자(T[int])를 벗긴 타입 식이다.
func unwrap(expr ast.Expr) ast.Expr {
	for {
		switch e := expr.(type) {
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		default:
			return expr
		}
	}
}

// typeParam은 name이 spec의 타입 매개변수인지 답한다.
func typeParam(spec *ast.TypeSpec, name string) bool {
	if spec.TypeParams == nil {
		return false
	}
	for _, field := range spec.TypeParams.List {
		for _, n := range field.Names {
			if n.Name == name {
				return true
			}
		}
	}
	return false
}

// predeclared는 Go가 미리 선언한 타입 이름이다. 모두 구조체가 아니다.
var predeclared = map[string]bool{
	"any": true, "bool": true, "byte": true, "comparable": true, "complex64": true, "complex128": true, "error": true,
	"float32": true, "float64": true, "int": true, "int8": true, "int16": true, "int32": true, "int64": true, "rune": true,
	"string": true, "uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true,
}
