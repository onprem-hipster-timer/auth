package policy

import (
	"context"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/inspect"
)

// guestLoginStep은 로그인 식별자로 게스트 요청을 가리는 단계다.
var guestLoginStep = CheckStep{
	Name: "게스트 로그인",
	Requests: "로그인의 GET 이외 요청. 식별자가 두 개 이상이면 거부한다. " +
		"식별자가 @" + inspect.GuestHandleDomain + " 주소이면 게스트 요청으로 분류한다",
	Responses: []Response{invalidRequestBody},
	Setting:   &envvar.GuestEnabled,
	refuse: func(rules *Rules, _ context.Context, r *request) *Refusal {
		return rules.guestLoginRefusal(r)
	},
}

// turnstileStep은 게스트 요청과 2단계 인증 제출의 Turnstile 토큰을 확인하는 단계다.
var turnstileStep = CheckStep{
	Name: "Turnstile",
	Requests: "앞 단계에서 게스트 요청이나 2단계 인증 설정 변경으로 분류된 로그인, 설정 변경 요청과, 2단계 인증을 켠 경우 method가 " +
		"totp, lookup_secret인 로그인 요청. X-Turnstile-Token이 없거나, 최대 길이를 초과하거나, " +
		"검증에 실패하거나, 이미 사용된 토큰이면 verification_failed로 응답한다. " +
		"Turnstile에 연결할 수 없거나 응답을 해석할 수 없으면 verification_unavailable로 응답한다",
	Responses: []Response{verifyFailed, verifyUnavailable},
	Setting:   &envvar.TurnstileSecretKey,
	refuse: func(rules *Rules, ctx context.Context, r *request) *Refusal {
		return rules.turnstileRefusal(ctx, r)
	},
}

// guestAddressStep은 인증·복구 제출의 게스트 주소를 거절하는 단계다.
var guestAddressStep = CheckStep{
	Name:      "게스트 주소",
	Requests:  "이메일 인증, 계정 복구의 GET 이외 요청. email이 @" + inspect.GuestHandleDomain + " 주소이면 거부한다(게스트 기능 비활성화 시에도 적용)",
	Responses: []Response{addressNotAccepted},
	refuse: func(_ *Rules, _ context.Context, r *request) *Refusal {
		if inspect.GuestAddressRefused(r.method, r.submitPath, r.submission) {
			return errorResponse(addressNotAccepted)
		}
		return nil
	},
}
