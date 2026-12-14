package inspect

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQueryRefused(t *testing.T) {
	cases := []struct {
		name    string
		method  string
		path    string
		refused bool
	}{
		{"로그인 제출에 쿼리 문자열이 없으면 넘긴다", "POST", "/self-service/login", false},
		{"로그인 제출에 flow만 있으면 넘긴다", "POST", "/self-service/login?flow=abc", false},
		{"로그인 제출의 flow 키가 대문자여도 넘긴다", "POST", "/self-service/login?FLOW=abc", false},
		{"로그인 제출의 flow 키가 퍼센트 인코딩돼 있어도 넘긴다", "POST", "/self-service/login?%66low=abc", false},
		{"로그인 제출에 값 없는 flow만 있으면 넘긴다", "POST", "/self-service/login?flow", false},
		{"로그인 제출에 빈 조각과 flow만 있으면 넘긴다", "POST", "/self-service/login?&flow=abc&", false},
		{"로그인 제출에 flow 밖의 키가 있으면 거절한다", "POST", "/self-service/login?flow=abc&identifier=a", true},
		{"로그인 제출에 flow가 두 번 오면 거절한다", "POST", "/self-service/login?flow=a&flow=b", true},
		{"로그인 제출에 빈 키가 있으면 거절한다", "POST", "/self-service/login?=x", true},
		{"로그인 제출에 잘못된 퍼센트 인코딩 키가 있으면 거절한다", "POST", "/self-service/login?%zzflow=a", true},
		{"로그인 제출의 flow 값이 잘못 퍼센트 인코딩돼 있으면 거절한다", "POST", "/self-service/login?flow=%zz", true},
		{"로그인 제출의 쿼리 문자열에 세미콜론이 있으면 거절한다", "POST", "/self-service/login?flow=a;b", true},
		{"로그인 제출에 대소문자만 다른 flow가 두 번 오면 거절한다", "POST", "/self-service/login?flow=a&FLOW=b", true},
		{"인증 GET에 대소문자만 다른 code가 두 번 오면 거절한다", "GET", "/self-service/verification?code=1&CODE=2", true},
		{"경로가 대문자이고 끝에 슬래시가 있어도 같은 제출로 보고 거절한다", "POST", "/Self-Service/Login//?a=1", true},
		{"가입 GET에 flow 밖의 키가 있으면 거절한다", "GET", "/self-service/registration?flow=a&traits.email=x", true},
		{"설정 제출에 flow 밖의 키가 있으면 거절한다", "PUT", "/self-service/settings?flow=a&method=password", true},
		{"복구 GET에 code가 있으면 거절한다", "GET", "/self-service/recovery?flow=a&code=1", true},
		{"인증 GET에 flow와 code가 하나씩 있으면 넘긴다", "GET", "/self-service/verification?flow=a&code=1", false},
		{"인증 GET에 code만 있으면 넘긴다", "GET", "/self-service/verification?code=1", false},
		{"인증 GET에 code가 두 번 오면 거절한다", "GET", "/self-service/verification?flow=a&code=1&code=2", true},
		{"인증 GET에 flow·code 밖의 키가 있으면 거절한다", "GET", "/self-service/verification?flow=a&email=x", true},
		{"인증 POST에 code가 있으면 거절한다", "POST", "/self-service/verification?flow=a&code=1", true},
		{"검사하지 않는 경로는 어떤 쿼리 문자열이든 넘긴다", "GET", "/self-service/login/browser?return_to=x&refresh=true", false},
		{"하위 경로는 검사하지 않고 넘긴다", "POST", "/self-service/login/api?x=1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.refused, QueryRefused(c.method, c.path), "QueryRefused(%q, %q)", c.method, c.path)
		})
	}
}
