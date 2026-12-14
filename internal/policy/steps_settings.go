package policy

import (
	"context"
)

// settingsSessionStep은 설정 변경 제출의 세션을 보는 단계다.
var settingsSessionStep = CheckStep{
	Name: "설정 변경 세션",
	Requests: "설정 변경의 GET 이외 요청. X-Session-Token이나 Cookie의 세션을 Kratos whoami로 조회한다. " +
		"복구 코드로 생성된 세션의 비밀번호 변경과, 게스트 기능이 활성화된 경우 게스트 세션의 profile 변경, 2단계 인증이 " +
		"활성화된 경우 게스트가 아닌 세션의 totp, lookup_secret 변경만 허용한다. 비밀번호 변경은 마지막 1단계 인증이 복구 " +
		"코드일 때만 허용한다(그 뒤의 2단계 인증은 보지 않는다). " +
		"게스트 세션의 profile 변경은 traits.handle이 세션의 handle과 같을 때만 허용하고, 다르면 guest_handle_immutable로 응답한다. " +
		"게스트 세션의 요청과 2단계 인증 변경은 Turnstile 확인 대상으로 분류한다. Kratos에 연결할 수 없거나 제한 시간 안에 " +
		"응답이 없는 경우에도 거부한다",
	Responses: []Response{settingsForbidden, guestHandleImmutable, sessionUnavailable},
	refuse: func(rules *Rules, ctx context.Context, r *request) *Refusal {
		if !r.settingsSubmit() {
			return nil
		}
		refusal, verify := rules.settingsRefusal(ctx, r)
		r.verify = verify
		return refusal
	},
}
