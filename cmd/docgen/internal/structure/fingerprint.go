package structure

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// Inputs는 구조 지문의 입력 줄이다. 패키지 경로마다 "package <경로>", 경로 앞 두 단계(cmd/policy, internal/ory)가 다른 패키지
// 사이의 import마다 "import <앞 두 단계> → <앞 두 단계>"이며, 정렬하고 중복을 뺀다. 파일, 줄 수, Go 패키지가 아닌 디렉터리는 넣지 않는다.
func Inputs(pkgs []Package) []string {
	var lines []string
	for _, p := range pkgs {
		lines = append(lines, "package "+p.Path)
		for _, imp := range p.Imports {
			if from, to := node(p.Path), node(imp); from != to {
				lines = append(lines, "import "+from+" → "+to)
			}
		}
	}
	slices.Sort(lines)
	return slices.Compact(lines)
}

// node는 패키지 경로 p의 앞 두 단계다. 구조 문서의 그림이 상자로 그리는 단위(cmd/policy, internal/policy, internal/ory)다.
func node(p string) string {
	parts := strings.SplitN(p, "/", 3)
	return strings.Join(parts[:min(2, len(parts))], "/")
}

// Fingerprint는 입력 줄을 정렬해 한 줄씩 이은 것의 SHA-256 앞 12자리(16진수)다.
func Fingerprint(inputs []string) string {
	lines := slices.Sorted(slices.Values(inputs))
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n") + "\n"))
	return hex.EncodeToString(sum[:])[:12]
}

// FingerprintDoc은 현재 구조의 지문과 그 입력 줄이다. 입력 줄을 함께 적어 구조가 바뀌면 이 파일의 diff에 바뀐 줄이 보인다.
func FingerprintDoc(pkgs []Package) string {
	inputs := Inputs(pkgs)
	return reviewedPage + "의 " + reviewedMarker + "에 쓰는 값: " + Fingerprint(inputs) + "\n\n" +
		"```text\n" + strings.Join(inputs, "\n") + "\n```\n"
}

// ParseInputs는 FingerprintDoc이 만든 doc에서 입력 줄을 읽는다.
func ParseInputs(doc string) []string {
	var lines []string
	for line := range strings.Lines(doc) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(line, "package ") || strings.HasPrefix(line, "import ") {
			lines = append(lines, line)
		}
	}
	return lines
}

// changes는 old에서 cur로 바뀐 입력 줄이다. 더한 줄은 "+ ", 뺀 줄은 "- "로 시작하고 package 줄은 경로만 적는다.
func changes(old, cur []string) []string {
	var out []string
	for _, l := range cur {
		if !slices.Contains(old, l) {
			out = append(out, "+ "+strings.TrimPrefix(l, "package "))
		}
	}
	for _, l := range old {
		if !slices.Contains(cur, l) {
			out = append(out, "- "+strings.TrimPrefix(l, "package "))
		}
	}
	return out
}
