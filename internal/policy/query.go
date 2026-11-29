package policy

import (
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// 쿼리 문자열에 flow만 받는 제출 경로
var inspectedSubmitPaths = map[string]bool{
	layout.SettingsSubmitPath:     true,
	layout.LoginSubmitPath:        true,
	layout.RegistrationSubmitPath: true,
	layout.VerificationSubmitPath: true,
	layout.RecoverySubmitPath:     true,
}

// submitPath는 요청 경로를 끝 슬래시 없이 소문자로 바꾼 검사 경로다
func submitPath(path string) string {
	return strings.ToLower(strings.TrimRight(path, "/"))
}

// queryRefused는 :path(경로?쿼리 문자열)의 쿼리 문자열을 받지 않는지 답한다.
//
// 검사 경로가 inspectedSubmitPaths면 쿼리 문자열의 키(대소문자 구분 없이)는 flow 하나뿐이어야 한다.
// 인증 경로의 GET은 인증 메일의 링크처럼 flow와 code를 하나씩까지 받는다. 그 밖의 경로는 보지 않는다.
func queryRefused(method, rawPath string) bool {
	path, query, _ := strings.Cut(rawPath, "?")
	sp := submitPath(path)
	if !inspectedSubmitPaths[sp] {
		return false
	}
	keys := queryKeys(query)
	if method == "GET" && sp == layout.VerificationSubmitPath {
		return !verificationLinkKeys(keys)
	}
	return !(len(keys) == 0 || len(keys) == 1 && keys[0] == "flow")
}

// verificationLinkKeys는 키가 flow, code뿐이고 각각 많아야 하나인지 답한다
func verificationLinkKeys(keys []string) bool {
	seen := map[string]bool{}
	for _, key := range keys {
		if key != "flow" && key != "code" || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

// queryKeys는 쿼리 문자열의 키를 차례대로 소문자로 돌려준다. 빈 조각은 건너뛰고 =가 없는 조각은 통째로 키다
func queryKeys(query string) []string {
	var keys []string
	for _, pair := range splitPairs(query) {
		keys = append(keys, strings.ToLower(pair[0]))
	}
	return keys
}

// splitPairs는 URL 인코딩 문자열을 &로 나눠 (키, 값) 쌍을 차례대로 돌려준다.
// 빈 조각은 건너뛰고, =가 없으면 값은 빈 문자열이며, 키와 값은 unquotePlus로 푼다
func splitPairs(s string) [][2]string {
	var pairs [][2]string
	for _, part := range strings.Split(s, "&") {
		if part == "" {
			continue
		}
		key, value, _ := strings.Cut(part, "=")
		pairs = append(pairs, [2]string{unquotePlus(key), unquotePlus(value)})
	}
	return pairs
}

// unquotePlus는 +를 공백으로, %XX를 그 바이트로 바꾼다. 16진수 두 자리가 따르지 않는 %는 그대로 둔다
func unquotePlus(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '+':
			b.WriteByte(' ')
		case s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			b.WriteByte(unhex(s[i+1])<<4 | unhex(s[i+2]))
			i += 2
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c <= '9':
		return c - '0'
	case c <= 'F':
		return c - 'A' + 10
	}
	return c - 'a' + 10
}
