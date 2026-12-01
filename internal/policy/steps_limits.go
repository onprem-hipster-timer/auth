package policy

import (
	"context"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// identifierLimitStep은 식별자로 세는 요청 제한 단계다.
var identifierLimitStep = CheckStep{
	Name: "식별자별 요청 제한",
	Requests: "로그인, 회원 가입, 이메일 인증, 계정 복구의 POST·PUT·PATCH·DELETE 요청. " +
		"메서드, 클라이언트 IP, 제출 경로, 식별자(앞뒤 공백을 제거하고 소문자로 변환한 값) 단위로 집계한다. " +
		"이 단계를 통과한 요청만 집계하며, 이후 단계에서 거부된 요청도 집계에 포함된다",
	Responses: []Response{tooManyRequests},
	Setting:   &envvar.RateLimitEnabled,
	refuse: func(rules *Rules, ctx context.Context, r *request) *Refusal {
		if rules.Counter == nil || !submitMethods[r.method] {
			return nil
		}
		if key, ok := identifierKey(r); ok {
			return rules.limitRefusal(ctx, key, rules.Limits.PerIdentifier)
		}
		return nil
	},
}
