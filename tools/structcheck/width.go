package structcheck

import (
	"fmt"
	"path"
)

// MaxChildDirs는 internal/, 묶음 디렉터리, 안쪽 internal/ 디렉터리가 바로 아래에 두는 디렉터리 수의 상한이다.
const MaxChildDirs = 8

// internalDir는 패키지를 모듈 안에서만 보이게 하는 디렉터리 이름이다.
const internalDir = "internal"

// checkWidth는 internal/ 아래에서 internal/ 자신, .go 파일이 없는 묶음 디렉터리, 이름이 internal인 디렉터리 가운데 바로 아래
// 디렉터리가 MaxChildDirs개를 넘는 곳을 돌려준다. testdata와 이름이 . 이나 _ 로 시작하는 디렉터리는 세지 않는다.
func checkWidth(dirs map[string]*sourceDir) []Problem {
	var problems []Problem
	for p, dir := range dirs {
		if p != internalDir && !isUnder(p, internalDir) {
			continue
		}
		if p != internalDir && path.Base(p) != internalDir && dir.hasGo {
			continue
		}
		if n := len(dir.subdirs); n > MaxChildDirs {
			problems = append(problems, Problem{Path: p + "/", Message: fmt.Sprintf(
				"바로 아래 디렉터리가 %d개로 %d개를 넘는다. 하위 패키지를 묶거나 줄인다", n, MaxChildDirs)})
		}
	}
	return problems
}

// isUnder는 p가 dir 아래 경로인지 답한다.
func isUnder(p, dir string) bool {
	return len(p) > len(dir) && p[:len(dir)] == dir && p[len(dir)] == '/'
}
