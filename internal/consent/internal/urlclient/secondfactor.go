package urlclient

import (
	"slices"

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// Member는 session의 identity가 회원 schema(kratosconfig.DefaultSchemaID)인지다. policy 서비스는 회원 세션의 2단계 인증 설정만
// Kratos로 넘기므로, 회원이 아닌 identity(게스트)는 2단계 인증을 등록할 수 없다.
func Member(session *kratosapi.Session) bool {
	return session != nil && session.Identity != nil && session.Identity.SchemaId == kratosconfig.DefaultSchemaID
}

// secondFactorMethods는 2단계 인증으로 보는 Kratos 세션의 인증 방법이다.
var secondFactorMethods = []kratosapi.SessionAuthenticationMethodMethod{
	kratosapi.SessionAuthenticationMethodMethodTotp, kratosapi.SessionAuthenticationMethodMethodLookupSecret,
}

// SecondFactorDone은 session이 AAL2이고 2단계 인증(totp, lookup_secret)을 거친 세션인지다. 마친 시각은 보지 않는다.
func SecondFactorDone(session *kratosapi.Session) bool {
	if session == nil || value(session.AuthenticatorAssuranceLevel) != kratosapi.Aal2 {
		return false
	}
	return slices.ContainsFunc(value(session.AuthenticationMethods), func(m kratosapi.SessionAuthenticationMethod) bool {
		return slices.Contains(secondFactorMethods, value(m.Method))
	})
}
