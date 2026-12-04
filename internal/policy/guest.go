package policy

import (
	"context"
	"log"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/inspect"
)

// TokenVerifier는 게스트 제출의 Turnstile 토큰을 확인한다(internal/adapter/turnstile). Verify는 토큰이 통과하면 true, 통과하지 못했거나
// 이미 받은 토큰이면 false이고, 확인할 수 없으면 err다.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (bool, error)
}

// TurnstileTokenMaxLength는 게스트 제출의 Turnstile 토큰(X-Turnstile-Token) 길이 상한이다.
const TurnstileTokenMaxLength = 2048

// guestLoginRefusal은 Guest가 켜져 있을 때 GET 밖의 로그인 제출의 식별자를 본다. 식별자가 둘 이상이면
// 400 invalid_request_body로 답하고, 식별자가 게스트 handle이면 r.guest를 켠다.
func (rules *Rules) guestLoginRefusal(r *request) *Refusal {
	if rules.Guest == nil || r.method == http.MethodGet || r.submitPath != layout.LoginSubmitPath {
		return nil
	}
	found, _ := inspect.Identifiers(r.submitPath, r.submission)
	if len(found) > 1 {
		return errorResponse(invalidRequestBody)
	}
	r.guest = len(found) == 1 && inspect.IsGuestHandle(found[0])
	return nil
}

// turnstileRefusal은 게스트 제출(게스트 handle 로그인, 게스트 세션의 설정 제출)의 X-Turnstile-Token을 확인한다.
// 게스트 제출이 아니면 확인하지 않는다.
//
//   - 토큰이 없거나 비었거나 2048바이트를 넘거나 통과하지 못하거나 이미 받은 토큰이면 403 guest_verification_failed
//   - 확인할 수 없으면 503 guest_verification_unavailable
func (rules *Rules) turnstileRefusal(ctx context.Context, r *request) *Refusal {
	if !r.guest || r.submitPath != layout.LoginSubmitPath && r.submitPath != layout.SettingsSubmitPath {
		return nil
	}
	if r.turnstileToken == "" || len(r.turnstileToken) > TurnstileTokenMaxLength {
		return errorResponse(guestVerifyFailed)
	}
	passed, err := rules.Guest.Turnstile.Verify(ctx, r.turnstileToken)
	if err != nil {
		log.Printf("Turnstile 확인 실패: %s %s: %v", r.method, r.submitPath, err)
		return errorResponse(guestVerifyUnavailable)
	}
	if !passed {
		return errorResponse(guestVerifyFailed)
	}
	return nil
}
