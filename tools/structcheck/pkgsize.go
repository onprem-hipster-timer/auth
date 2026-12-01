package structcheck

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"strings"
)

// MaxPackageLines는 한 디렉터리의 한 패키지가 _test.go와 생성 코드 파일을 빼고 두는 코드 줄 수의 상한이다.
const MaxPackageLines = 800

// checkPackageSize는 dir의 패키지마다 _test.go와 생성 코드 파일을 뺀 파일의 코드 줄 수를 더해 MaxPackageLines를 넘으면 어긴
// 곳으로 돌려준다. 같은 디렉터리의 같은 패키지 이름을 한 패키지로 본다(빌드 태그와 상관없이 모든 파일). 디렉터리에 패키지가
// 둘 이상이면 문구에 패키지 이름을 적는다.
func checkPackageSize(dir *sourceDir) []Problem {
	lines := map[string]int{}
	for _, f := range dir.files {
		n := f.lines
		if ast.IsGenerated(f.ast) {
			n = 0
		}
		lines[f.ast.Name.Name] += n
	}
	var problems []Problem
	for name, n := range lines {
		if n <= MaxPackageLines {
			continue
		}
		subject := "코드가"
		if len(lines) > 1 {
			subject = "패키지 " + name + "의 코드가"
		}
		problems = append(problems, Problem{Path: dir.path + "/", Message: fmt.Sprintf(
			"%s %d줄로 %d줄을 넘는다. 여러 패키지로 나누고, 한 패키지만 쓰는 패키지는 그 패키지의 internal/ 아래에 둔다",
			subject, n, MaxPackageLines)})
	}
	return problems
}

// codeLines는 src의 코드 줄 수를 revive의 file-length-limit(skipComments, skipBlankLines)와 같은 방법으로 센다. 모든 줄에서
// 공백만 있는 줄을 빼고, // 주석은 하나마다 한 줄을, /* */ 주석은 하나마다 그 주석이 걸친 줄 수를 뺀다. 그래서 코드 뒤에 주석이
// 붙은 줄과 여러 줄 /* */ 주석이 끝난 뒤 코드가 이어지는 줄은 세지 않고, //go:build 줄은 주석으로 빠지며, package 줄은 센다.
// file은 src를 주석과 함께 구문 분석한 것이다. 줄이 bufio.Scanner의 한도보다 길면 err다.
func codeLines(src []byte, file *ast.File) (int, error) {
	lines := 0
	scanner := bufio.NewScanner(bytes.NewReader(src))
	for scanner.Scan() {
		if len(bytes.TrimSpace(scanner.Bytes())) > 0 {
			lines++
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	for _, group := range file.Comments {
		for _, c := range group.List {
			if len(c.Text) < 2 {
				continue
			}
			switch c.Text[1] {
			case '/':
				lines--
			case '*':
				lines -= strings.Count(c.Text, "\n") + 1
			}
		}
	}
	return lines, nil
}
