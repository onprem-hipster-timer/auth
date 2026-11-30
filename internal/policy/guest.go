package policy

import (
	"context"
	"log"
	"net/http"
	"strings"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// Guest는 게스트 규칙의 설정이다. Server.Guest가 nil이면 게스트 규칙이 꺼져 있다(GUEST_ENABLED=false).
type Guest struct {
	// SchemaID는 Kratos의 게스트 identity schema id다(KRATOS_GUEST_SCHEMA_ID)
	SchemaID  string
	Turnstile TokenVerifier
}

// TokenVerifier는 게스트 제출의 Turnstile 토큰을 확인한다(internal/turnstile). Verify는 토큰이 통과하면 true, 통과하지 못했거나
// 이미 받은 토큰이면 false이고, 확인할 수 없으면 err다.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (bool, error)
}

// 게스트 제출의 Turnstile 토큰을 담는 요청 헤더와 그 길이 상한.
const (
	turnstileTokenHeader    = "x-turnstile-token"
	TurnstileTokenMaxLength = 2048
)

// 게스트 로그인 식별자(handle) "<게스트 id>@<이 도메인>"의 도메인.
const guestHandleDomain = "guest.invalid"

// isGuestHandle은 normalizeIdentifier로 맞춘 문자열이 게스트 handle 도메인 주소인지 답한다.
func isGuestHandle(value any) bool {
	s, isString := value.(string)
	return isString && strings.HasSuffix(normalizeIdentifier(s), "@"+guestHandleDomain)
}

// guestLoginRefusal은 Guest가 켜져 있을 때 GET 밖의 로그인 제출의 식별자를 본다. 식별자가 둘 이상이면
// 400 invalid_request_body로 답하고, 식별자가 게스트 handle이면 r.guest를 켠다.
func (s *Server) guestLoginRefusal(r *request, body []byte) *extprocv3.ProcessingResponse {
	if s.Guest == nil || r.method == http.MethodGet || r.submitPath != layout.LoginSubmitPath {
		return nil
	}
	found, _ := submittedIdentifiers(r.submitPath, r.contentType, body)
	if len(found) > 1 {
		return errorResponse(invalidRequestBody)
	}
	r.guest = len(found) == 1 && isGuestHandle(found[0])
	return nil
}

// turnstileRefusal은 게스트 제출(게스트 handle 로그인, 게스트 세션의 설정 제출)의 X-Turnstile-Token을 확인한다.
// 게스트 제출이 아니면 확인하지 않는다.
//
//   - 토큰이 없거나 비었거나 2048바이트를 넘거나 통과하지 못하거나 이미 받은 토큰이면 403 guest_verification_failed
//   - 확인할 수 없으면 503 guest_verification_unavailable
func (s *Server) turnstileRefusal(ctx context.Context, r *request) *extprocv3.ProcessingResponse {
	if !r.guest || r.submitPath != layout.LoginSubmitPath && r.submitPath != layout.SettingsSubmitPath {
		return nil
	}
	if r.turnstileToken == "" || len(r.turnstileToken) > TurnstileTokenMaxLength {
		return errorResponse(guestVerifyFailed)
	}
	passed, err := s.Guest.Turnstile.Verify(ctx, r.turnstileToken)
	if err != nil {
		log.Printf("Turnstile 확인 실패: %s %s: %v", r.method, r.submitPath, err)
		return errorResponse(guestVerifyUnavailable)
	}
	if !passed {
		return errorResponse(guestVerifyFailed)
	}
	return nil
}

// guestAddressRefused는 GET 밖의 인증·복구 제출의 email이 게스트 handle 도메인 주소인지 답한다.
func guestAddressRefused(r *request, body []byte) bool {
	if r.method == http.MethodGet ||
		r.submitPath != layout.VerificationSubmitPath && r.submitPath != layout.RecoverySubmitPath {
		return false
	}
	found, _ := submittedIdentifiers(r.submitPath, r.contentType, body)
	return len(found) == 1 && isGuestHandle(found[0])
}

const (
	addressNotAcceptedJSON = `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request",` +
		`"reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`
	guestVerificationFailedJSON = `{"error":{"id":"guest_verification_failed","code":403,"status":"Forbidden",` +
		`"reason":"확인을 통과하지 못했습니다. 다시 시도하세요."}}`
	guestVerificationUnavailableJSON = `{"error":{"id":"guest_verification_unavailable","code":503,` +
		`"status":"Service Unavailable","reason":"확인 서비스에 연결할 수 없습니다."}}`
)
