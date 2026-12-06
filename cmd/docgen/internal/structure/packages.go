// Package structure는 go list로 읽은 묶음별 패키지 목록과 공용 패키지 사용 표를 만든다.
package structure

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"slices"
	"strings"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/docformat"
)

// 사용 표의 행(서비스 쪽)과 열(공용 패키지). internal/ 아래 묶음은 둘 중 하나에 있어야 한다.
var (
	usageRows    = []string{"cmd/policy", "internal/extproc", "internal/policy", "internal/consent", "internal/clientid"}
	usageColumns = []string{"internal/apierror", "internal/ory", "internal/adapter", "internal/config"}
)

// 패키지 목록을 묶음마다 나누는 최상위 디렉터리. internal/은 그 아래 디렉터리마다 묶음이다.
var packageRoots = []string{"cmd", "tools"}

// GoList는 go list로 읽은 모듈의 cmd, internal, tools 패키지다. 모듈 경로는 root의 go.mod에서 읽는다.
func GoList(ctx context.Context, root fs.FS) ([]Package, error) {
	mod, err := fs.ReadFile(root, "go.mod")
	if err != nil {
		return nil, err
	}
	module := ""
	for line := range strings.Lines(string(mod)) {
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			module = strings.TrimSpace(rest)
		}
	}
	if module == "" {
		return nil, errors.New("go.mod에 module 줄이 없음")
	}
	var patterns []string
	for _, dir := range []string{"cmd", "internal", "tools"} {
		patterns = append(patterns, module+"/"+dir+"/...")
	}
	args := append([]string{"list", "-json"}, patterns...)
	out, err := exec.CommandContext(ctx, "go", args...).Output() //nolint:gosec // 인자는 go.mod의 모듈 경로로 만든 패키지 경로다
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	return decodePackages(bytes.NewReader(out), module)
}

// decodePackages는 go list -json 출력 r에서 module 안의 패키지와 그 패키지가 import하는 module 안 패키지를 읽는다.
// 테스트 파일의 import(TestImports, XTestImports)는 보지 않는다.
func decodePackages(r io.Reader, module string) ([]Package, error) {
	var pkgs []Package
	dec := json.NewDecoder(bufio.NewReader(r))
	for {
		var p struct {
			ImportPath string
			Imports    []string
		}
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		path, ok := strings.CutPrefix(p.ImportPath, module+"/")
		if !ok {
			continue
		}
		pkg := Package{Path: path, Imports: []string{}}
		for _, imp := range p.Imports {
			if rel, ok := strings.CutPrefix(imp, module+"/"); ok {
				pkg.Imports = append(pkg.Imports, rel)
			}
		}
		slices.Sort(pkg.Imports)
		pkgs = append(pkgs, pkg)
	}
	slices.SortFunc(pkgs, func(a, b Package) int { return strings.Compare(a.Path, b.Path) })
	return pkgs, nil
}

// area는 패키지 경로 p의 묶음이다. internal/ 아래는 그 바로 아래 디렉터리, 나머지는 최상위 디렉터리다.
func area(p string) string {
	parts := strings.SplitN(p, "/", 3)
	if parts[0] == "internal" && len(parts) > 1 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// inTree는 p가 tree 패키지 자신이거나 그 아래(안쪽 internal/ 포함) 패키지인지 답한다.
func inTree(p, tree string) bool {
	return p == tree || strings.HasPrefix(p, tree+"/")
}

// PackagesDoc은 묶음마다 패키지 목록, 서비스 쪽이 공용 패키지를 쓰는지 적은 표, 공용 패키지끼리의 import 목록이다. 구역마다
// <!-- packages:<묶음>:start -->, <!-- packages:usage:start -->, <!-- packages:shared-imports:start -->와 end 표시로 감싼다.
// internal/ 아래 묶음이 사용 표의 행에도 열에도 없으면 오류다.
func PackagesDoc(pkgs []Package) (string, error) {
	areas := slices.Clone(packageRoots)
	for _, p := range pkgs {
		if a := area(p.Path); !slices.Contains(areas, a) {
			if strings.HasPrefix(a, "internal/") && !slices.Contains(usageRows, a) && !slices.Contains(usageColumns, a) {
				return "", fmt.Errorf("%s가 사용 표(usageRows, usageColumns)에 없음", a)
			}
			areas = append(areas, a)
		}
	}
	slices.Sort(areas)
	var b strings.Builder
	for _, a := range areas {
		b.WriteString(block(a, packageList(pkgs, a)) + "\n")
	}
	b.WriteString(block("usage", usageTable(pkgs)) + "\n")
	b.WriteString(block("shared-imports", sharedImports(pkgs)))
	return b.String(), nil
}

func block(name, body string) string {
	return "<!-- packages:" + name + ":start -->\n\n" + body + "\n<!-- packages:" + name + ":end -->\n"
}

// packageList는 묶음 a의 패키지 표다. 패키지가 없으면 그렇다고 적는다.
func packageList(pkgs []Package, a string) string {
	rows := [][]string{{"패키지"}}
	for _, p := range pkgs {
		if area(p.Path) == a {
			rows = append(rows, []string{code(p.Path)})
		}
	}
	if len(rows) == 1 {
		return "패키지 없음\n"
	}
	return docformat.Table(rows)
}

// usageTable은 usageRows의 패키지(그 아래 패키지 포함)가 usageColumns 묶음의 패키지를 import하면 ●를 적은 표다. 묶음 경로에
// 패키지가 없으면 열 이름 끝에 /를 붙인다.
func usageTable(pkgs []Package) string {
	var b strings.Builder
	b.WriteString("| 사용하는 쪽 |")
	for _, col := range usageColumns {
		name := col
		if !slices.ContainsFunc(pkgs, func(p Package) bool { return p.Path == col }) {
			name += "/"
		}
		b.WriteString(" " + code(name) + " |")
	}
	b.WriteString("\n| --- |" + strings.Repeat(" :---: |", len(usageColumns)) + "\n")
	for _, row := range usageRows {
		b.WriteString("| " + code(row) + " |")
		for _, col := range usageColumns {
			mark := ""
			if imports(pkgs, row, col) {
				mark = "●"
			}
			b.WriteString(" " + mark + " |")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// imports는 from 아래 패키지 가운데 to 아래 패키지를 import하는 것이 있는지 답한다.
func imports(pkgs []Package, from, to string) bool {
	for _, p := range pkgs {
		if inTree(p.Path, from) && slices.ContainsFunc(p.Imports, func(imp string) bool { return inTree(imp, to) }) {
			return true
		}
	}
	return false
}

// sharedImports는 usageColumns의 한 묶음 패키지가 다른 묶음 패키지를 import하는 것을 한 줄씩 적은 목록이다.
func sharedImports(pkgs []Package) string {
	var lines []string
	for _, p := range pkgs {
		if !slices.Contains(usageColumns, area(p.Path)) {
			continue
		}
		for _, imp := range p.Imports {
			if a := area(imp); a != area(p.Path) && slices.Contains(usageColumns, a) {
				lines = append(lines, "- "+code(p.Path)+" → "+code(imp)+"\n")
			}
		}
	}
	if len(lines) == 0 {
		return "없음\n"
	}
	return strings.Join(lines, "")
}
