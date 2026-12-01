package screenstest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// screensDir는 예시 화면이 있는 디렉터리다.
const screensDir = "../../examples/screens"

// readScreen은 예시 화면의 파일 name을 읽는다.
func readScreen(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(screensDir, name))
	require.NoError(t, err)
	return string(data)
}

// submitCall은 제출 값을 담는 객체가 시작하는 곳이다: submit(flow, { ... })와 페이지가 그 값을 넘기는 send({ ... }).
var submitCall = regexp.MustCompile(`\b(?:submit\(flow, |send\()\{`)

// submitKeys는 src의 제출 호출마다 객체의 최상위 키를 돌려준다. ...으로 펼친 값은 건너뛴다.
func submitKeys(src string) [][]string {
	var calls [][]string
	for _, loc := range submitCall.FindAllStringIndex(src, -1) {
		calls = append(calls, objectKeys(src[loc[1]:]))
	}
	return calls
}

// objectKeys는 여는 중괄호 바로 뒤의 src에서 그 객체의 최상위 키를 읽는다.
func objectKeys(src string) []string {
	var keys []string
	depth, start := 0, 0
	for i, r := range src {
		switch r {
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			if depth == 0 {
				return appendKey(keys, src[start:i])
			}
			depth--
		case ',':
			if depth == 0 {
				keys = appendKey(keys, src[start:i])
				start = i + 1
			}
		}
	}
	return keys
}

// appendKey는 객체 항목 하나(key: value 또는 ...value)의 키를 keys에 더한다.
func appendKey(keys []string, entry string) []string {
	entry = strings.TrimSpace(entry)
	if entry == "" || strings.HasPrefix(entry, "...") {
		return keys
	}
	key, _, _ := strings.Cut(entry, ":")
	return append(keys, strings.TrimSpace(key))
}

// methodValue는 method 키의 문자열 값이다.
var methodValue = regexp.MustCompile(`method: "([a-z_]+)"`)
