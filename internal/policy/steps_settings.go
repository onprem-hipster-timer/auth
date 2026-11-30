package policy

import (
	"context"
)

// settingsSessionStep은 설정 변경 제출의 세션을 보는 단계다.
var settingsSessionStep = CheckStep{
	Name: "설정 변경 세션",
	Requests: "설정 변경의 GET 이외 요청. X-Session-Token이나 Cookie의 세션을 Kratos whoami로 조회한다. " +
		"복구 코드로 생성된 세션의 비밀번호 변경과, 게스트 기능이 활성화된 경우 게스트 세션의 profile 변경만 허용한다. " +
		"게스트 세션의 profile 변경은 traits.handle이 세션의 handle과 같을 때만 허용하고, 다르면 guest_handle_immutable로 응답한다. " +
		"게스트 세션의 요청은 게스트 요청으로 분류한다. Kratos에 연결할 수 없거나 제한 시간 안에 응답이 없는 경우에도 거부한다",
	Responses: []Response{settingsForbidden, guestHandleImmutable, sessionUnavailable},
	refuse: func(rules *Rules, ctx context.Context, r *request) *Refusal {
		if !r.settingsSubmit() {
			return nil
		}
		refusal, identityID, guest := rules.settingsRefusal(ctx, r)
		r.identityID, r.guest = identityID, guest
		return refusal
	},
}
