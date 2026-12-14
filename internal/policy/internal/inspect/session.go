package inspect

import (
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// Identity는 whoami 세션의 identity다. 세션이나 identity가 없으면 nil이다.
func Identity(session *kratosapi.Session) *kratosapi.Identity {
	if session == nil {
		return nil
	}
	return session.Identity
}

// IdentityID는 whoami 세션의 identity.id다. 없으면 빈 값이다.
func IdentityID(session *kratosapi.Session) string {
	if identity := Identity(session); identity != nil {
		return identity.Id
	}
	return ""
}

// 세션 identity의 traits에서 게스트 handle을 담는 키.
const handleTrait = "handle"

// Handle은 whoami 세션의 identity.traits.handle이다. 문자열이 아니면 ok가 false다.
func Handle(session *kratosapi.Session) (handle string, ok bool) {
	identity := Identity(session)
	if identity == nil {
		return "", false
	}
	traits, _ := identity.Traits.(map[string]any)
	handle, ok = traits[handleTrait].(string)
	return handle, ok
}

// SameHandle은 제출의 traits.handle이 문자열이고, NormalizeIdentifier로 맞춘 값이 세션의 handle current와 같은지 답한다.
// 게스트의 설정 변경은 handle을 변경할 수 없다.
func SameHandle(current string, sub *submission.Submission) bool {
	found := sub.TraitsHandle()
	if len(found) != 1 {
		return false
	}
	submitted, isString := found[0].(string)
	return isString && NormalizeIdentifier(submitted) == NormalizeIdentifier(current)
}

// LastFirstFactorMethod는 whoami 세션의 authentication_methods 중 2단계 인증(totp, lookup_secret)이 아닌 마지막 방법이다.
// 1단계 인증 뒤에 마친 2단계 인증은 건너뛴다. 없으면 빈 값이다.
func LastFirstFactorMethod(session *kratosapi.Session) kratosapi.SessionAuthenticationMethodMethod {
	if session == nil || session.AuthenticationMethods == nil {
		return ""
	}
	methods := *session.AuthenticationMethods
	for i := len(methods) - 1; i >= 0; i-- {
		if methods[i].Method == nil {
			return ""
		}
		if m := *methods[i].Method; !submission.SecondFactorMethod(string(m)) {
			return m
		}
	}
	return ""
}
