package main

import (
	"net"
	"strconv"
	"strings"
	"time"
)

// table은 첫 행을 머리로 둔 Markdown 표다.
func table(rows [][]string) string {
	var b strings.Builder
	for i, row := range rows {
		b.WriteString("| " + strings.Join(row, " | ") + " |\n")
		if i == 0 {
			b.WriteString(strings.Repeat("| --- ", len(row)) + "|\n")
		}
	}
	return b.String()
}

func code(s string) string {
	return "`" + s + "`"
}

func address(host string, port uint32) string {
	return code(net.JoinHostPort(host, strconv.Itoa(int(port))))
}

func seconds(d time.Duration) string {
	if d%time.Second != 0 {
		return d.String()
	}
	return strconv.Itoa(int(d/time.Second)) + "초"
}

func count(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// label은 Mermaid의 따옴표 안 글자로 쓸 수 있게 큰따옴표를 바꾼 s다.
func label(s string) string {
	return strings.ReplaceAll(s, `"`, "#quot;")
}
