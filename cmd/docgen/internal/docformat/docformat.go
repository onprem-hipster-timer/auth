// Package docformat는 docs/_generated 파일의 공통 형식이다: 머리말, Markdown 표, 코드 표기, 시간·수 표기, 접힌 상자, 표에 적는
// 프로세스 이름.
package docformat

import (
	"net"
	"strconv"
	"strings"
	"time"
)

// Table은 첫 행을 머리로 둔 Markdown 표다.
func Table(rows [][]string) string {
	var b strings.Builder
	for i, row := range rows {
		b.WriteString("| " + strings.Join(row, " | ") + " |\n")
		if i == 0 {
			b.WriteString(strings.Repeat("| --- ", len(row)) + "|\n")
		}
	}
	return b.String()
}

// Code는 s를 Markdown 코드로 쓴 것이다.
func Code(s string) string {
	return "`" + s + "`"
}

// Address는 host:port를 코드로 쓴 것이다.
func Address(host string, port uint32) string {
	return Code(net.JoinHostPort(host, strconv.Itoa(int(port))))
}

// Seconds는 d를 초 단위(초로 나누어떨어지지 않으면 Go 표기)로 쓴 것이다.
func Seconds(d time.Duration) string {
	if d%time.Second != 0 {
		return d.String()
	}
	return strconv.Itoa(int(d/time.Second)) + "초"
}

// Count는 n을 세 자리마다 쉼표로 끊어 쓴 것이다.
func Count(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Label은 Mermaid의 따옴표 안 글자로 쓸 수 있게 큰따옴표를 바꾼 s다.
func Label(s string) string {
	return strings.ReplaceAll(s, `"`, "#quot;")
}

// Collapsed는 title을 제목으로 단 접힌 note 상자에 language 코드 블록 content를 담은 것이다. others가 있으면 코드 블록 앞에
// 이 Jsonnet을 함께 쓰는 위치로 적는다.
func Collapsed(title string, others []string, language, content string) string {
	body := ""
	if len(others) > 0 {
		body = "이 Jsonnet을 함께 쓰는 위치 " + strings.Join(others, ", ") + "\n\n"
	}
	body += "```" + language + "\n" + strings.TrimSuffix(content, "\n") + "\n```"
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = "    " + line
		}
	}
	return `??? note "` + strings.ReplaceAll(title, `"`, "&quot;") + "\"\n\n" + strings.Join(lines, "\n") + "\n"
}

// 표에 적는 프로세스 이름.
const (
	EnvoyName      = "Envoy"
	PolicyName     = "policy 서비스"
	ConsentName    = "인가 서비스"
	HookClientName = "hook-client"
)

// Header는 생성한 파일마다 맨 앞에 두는 머리말이다.
const Header = "<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->\n\n"
