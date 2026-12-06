package policy

import (
	"context"
	"log"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/inspect"
)

// TokenVerifier는 확인할 제출의 Turnstile 토큰을 확인한다(internal/adapter/turnstile). Verify는 토큰이 통과하면 true, 통과하지 못했거나
// 이미 받은 토큰이면 false이고, 확인할 수 없으면 err다.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (bool, error)
}

// TurnstileTokenMaxLength는 확인할 제출의 Turnstile 토큰(X-Turnstile-Token) 길이 상한이다.
const TurnstileTokenMaxLength = 2048

// guestLoginRefusal은 Guest가 켜져 있을 때 GET 밖의 로그인 제출의 식별자를 본다. 식별자가 둘 이상이면
// 400 invalid_request_body로 답하고, 식별자가 게스트 handle이면 r.verify를 켠다.
func (rules *Rules) guestLoginRefusal(r *request) *Refusal {
	if rules.Guest == nil || r.method == http.MethodGet || r.submitPath != layout.LoginSubmitPath {
		return nil
	}
	found, _ := inspect.Identifiers(r.submitPath, r.submission)
	if len(found) > 1 {
		return errorResponse(invalidRequestBody)
	}
	r.verify = len(found) == 1 && inspect.IsGuestHandle(found[0])
	return nil
}

// turnstileRefusal은 확인할 제출(앞 단계가 r.verify를 켠 게스트 handle 로그인과 설정 제출, 2단계 인증 로그인 제출)의
// X-Turnstile-Token을 확인한다. 그 밖의 제출은 확인하지 않는다.
//
//   - 토큰이 없거나 비었거나 2048바이트를 넘거나 통과하지 못하거나 이미 받은 토큰이면 403 verification_failed
//   - 확인할 수 없으면(Turnstile이 없는 경우 포함) 503 verification_unavailable
func (rules *Rules) turnstileRefusal(ctx context.Context, r *request) *Refusal {
	verify := r.verify && (r.submitPath == layout.LoginSubmitPath || r.submitPath == layout.SettingsSubmitPath)
	if !verify && !rules.secondFactorLogin(r) {
		return nil
	}
	if r.turnstileToken == "" || len(r.turnstileToken) > TurnstileTokenMaxLength {
		return errorResponse(verifyFailed)
	}
	if rules.Turnstile == nil {
		return errorResponse(verifyUnavailable)
	}
	passed, err := rules.Turnstile.Verify(ctx, r.turnstileToken)
	if err != nil {
		log.Printf("Turnstile 확인 실패: %s %s: %v", r.method, r.submitPath, err)
		return errorResponse(verifyUnavailable)
	}
	if !passed {
		return errorResponse(verifyFailed)
	}
	return nil
}
