package structcheck

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"math"
	"slices"
	"strings"
)

// PackageSizeDeviations는 패키지 크기 기준을 중앙값에서 흩어짐(madScale × MAD)의 몇 배 위에 두는지다.
const PackageSizeDeviations = 3

// madScale은 정규분포에서 MAD를 표준편차로 바꾸는 일치 상수다.
const madScale = 1.4826

// checkPackageSize는 dirs의 모든 패키지 크기(코드 줄 수)로 기준 = 중앙값 + PackageSizeDeviations × madScale × MAD를 셈하고,
// 크기가 기준보다 큰 패키지를 어긴 곳으로 돌려준다. 기준은 저장소의 패키지가 바뀔 때마다 함께 움직인다. 디렉터리에 패키지가
// 둘 이상이면 문구에 패키지 이름을 적는다.
func checkPackageSize(dirs map[string]*sourceDir) []Problem {
	var members []packageSize
	for _, dir := range dirs {
		members = append(members, packageSizes(dir)...)
	}
	if len(members) == 0 {
		return nil
	}
	sizes := make([]float64, len(members))
	for i, m := range members {
		sizes[i] = float64(m.lines)
	}
	center := median(sizes)
	deviations := make([]float64, len(sizes))
	for i, size := range sizes {
		deviations[i] = math.Abs(size - center)
	}
	spread := madScale * median(deviations)
	limit := center + PackageSizeDeviations*spread
	var problems []Problem
	for _, m := range members {
		if float64(m.lines) <= limit {
			continue
		}
		subject := "코드가"
		if m.shared {
			subject = "패키지 " + m.name + "의 코드가"
		}
		problems = append(problems, Problem{Path: m.dir + "/", Message: fmt.Sprintf(
			"%s %d줄로 기준 %s줄을 넘는다(패키지 %d개의 중앙값 %s줄 + %d × 흩어짐 %s줄). "+
				"여러 패키지로 나누고, 한 패키지만 쓰는 패키지는 그 패키지의 internal/ 아래에 둔다",
			subject, m.lines, tenths(limit), len(members), tenths(center), PackageSizeDeviations, tenths(spread))})
	}
	return problems
}

// packageSizes는 dir의 패키지마다 _test.go와 생성 코드 파일을 뺀 파일의 코드 줄 수를 더한다. 그런 파일이 없는 패키지는 없다.
// 같은 디렉터리의 같은 패키지 이름을 한 패키지로 본다(빌드 태그와 상관없이 모든 파일).
func packageSizes(dir *sourceDir) []packageSize {
	lines := map[string]int{}
	for _, f := range dir.files {
		if !ast.IsGenerated(f.ast) {
			lines[f.ast.Name.Name] += f.lines
		}
	}
	var sizes []packageSize
	for name, n := range lines {
		sizes = append(sizes, packageSize{dir: dir.path, name: name, lines: n, shared: len(lines) > 1})
	}
	return sizes
}

// median은 values의 중앙값이다. 개수가 짝수면 가운데 두 값의 평균이다. values는 비어 있지 않다.
func median(values []float64) float64 {
	sorted := slices.Sorted(slices.Values(values))
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

// tenths는 x를 소수 첫째 자리까지 내려 적는다. 기준보다 큰 패키지의 줄 수는 적힌 기준보다 늘 크다.
func tenths(x float64) string {
	return fmt.Sprintf("%.1f", math.Floor(x*10)/10)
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
