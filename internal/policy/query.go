package policy

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 쿼리 문자열에 flow만 받는 제출 경로.
var inspectedSubmitPaths = map[string]bool{
	layout.SettingsSubmitPath:     true,
	layout.LoginSubmitPath:        true,
	layout.RegistrationSubmitPath: true,
	layout.VerificationSubmitPath: true,
	layout.RecoverySubmitPath:     true,
}

// submitPath는 요청 경로를 끝 슬래시 없이 소문자로 바꾼 검사 경로다.
func submitPath(path string) string {
	return strings.ToLower(strings.TrimRight(path, "/"))
}

// queryRefused는 :path(경로?쿼리 문자열)의 쿼리 문자열을 받지 않는지 답한다.
//
// 검사 경로가 inspectedSubmitPaths면 쿼리 문자열의 키(대소문자 구분 없이)는 flow 하나뿐이어야 한다.
// 인증 경로의 GET은 인증 메일의 링크처럼 flow와 code를 하나씩까지 받는다. 쿼리 문자열을 url.ParseQuery로
// 읽을 수 없으면(잘못된 퍼센트 인코딩, 세미콜론) 받지 않는다. 그 밖의 경로는 보지 않는다.
func queryRefused(method, rawPath string) bool {
	path, query, _ := strings.Cut(rawPath, "?")
	sp := submitPath(path)
	if !inspectedSubmitPaths[sp] {
		return false
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return true
	}
	allowed := map[string]bool{"flow": true}
	if method == http.MethodGet && sp == layout.VerificationSubmitPath {
		allowed["code"] = true
	}
	seen := map[string]bool{}
	for key, list := range values {
		key = strings.ToLower(key)
		if !allowed[key] || seen[key] || len(list) > 1 {
			return true
		}
		seen[key] = true
	}
	return false
}
