// Package inspect는 검사 규칙(internal/policy)이 Kratos 요청의 경로와 쿼리 문자열, 제출의 식별자, whoami 세션에서 보는 값이다.
// 응답과 로그, 단계의 순서는 internal/policy가 정한다.
package inspect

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

// Inspected는 검사 경로 submitPath가 쿼리 문자열과 본문을 검사하는 제출 경로인지 답한다.
func Inspected(submitPath string) bool {
	return inspectedSubmitPaths[submitPath]
}

// PathOnly는 경로에서 쿼리 문자열을 뗀 것이다.
func PathOnly(path string) string {
	return strings.SplitN(path, "?", 2)[0]
}

// SubmitPath는 요청 경로를 끝 슬래시 없이 소문자로 바꾼 검사 경로다.
func SubmitPath(path string) string {
	return strings.ToLower(strings.TrimRight(path, "/"))
}

// QueryRefused는 :path(경로?쿼리 문자열)의 쿼리 문자열을 받지 않는지 답한다.
//
// 검사 경로가 inspectedSubmitPaths면 쿼리 문자열의 키(대소문자 구분 없이)는 flow 하나뿐이어야 한다.
// 인증 경로의 GET은 인증 메일의 링크처럼 flow와 code를 하나씩까지 받는다. 쿼리 문자열을 url.ParseQuery로
// 읽을 수 없으면(잘못된 퍼센트 인코딩, 세미콜론) 받지 않는다. 그 밖의 경로는 보지 않는다.
func QueryRefused(method, rawPath string) bool {
	path, query, _ := strings.Cut(rawPath, "?")
	sp := SubmitPath(path)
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
