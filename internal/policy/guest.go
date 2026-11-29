package policy

import (
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// 게스트 로그인 식별자(handle) "<게스트 id>@<이 도메인>"의 도메인
const guestHandleDomain = "guest.invalid"

// isGuestHandle은 normalizeIdentifier로 맞춘 문자열이 게스트 handle 도메인 주소인지 답한다
func isGuestHandle(value any) bool {
	s, isString := value.(string)
	return isString && strings.HasSuffix(normalizeIdentifier(s), "@"+guestHandleDomain)
}

// guestAddressRefused는 GET 밖의 인증·복구 제출의 email이 게스트 handle 도메인 주소인지 답한다
func guestAddressRefused(r *request, body []byte) bool {
	if r.method == "GET" || r.submitPath != layout.VerificationSubmitPath && r.submitPath != layout.RecoverySubmitPath {
		return false
	}
	found, _ := submittedIdentifiers(r.submitPath, r.contentType, body)
	return len(found) == 1 && isGuestHandle(found[0])
}

const addressNotAcceptedJSON = `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request","reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`
