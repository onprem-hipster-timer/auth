package urlclient

import (
	"slices"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// Member는 session의 identity가 회원 schema(kratosconfig.DefaultSchemaID)인지다. policy 서비스는 회원 세션의 2단계 인증 설정만
// Kratos로 넘기므로, 회원이 아닌 identity(게스트)는 2단계 인증을 등록할 수 없다.
func Member(session *kratosapi.Session) bool {
	return session != nil && session.Identity != nil && session.Identity.SchemaId == kratosconfig.DefaultSchemaID
}

// SecondFactorMaxAge는 client_id가 https 주소인 클라이언트의 인가에 인정하는 2단계 인증의 나이 상한이다. Kratos 로그인 플로우의
// 기본 유효 시간(10분) 안에 마친 2단계 인증만 그 인가 직전의 로그인에서 마친 것으로 본다.
const SecondFactorMaxAge = 10 * time.Minute

// secondFactorMethods는 2단계 인증으로 보는 Kratos 세션의 인증 방법이다.
var secondFactorMethods = []kratosapi.SessionAuthenticationMethodMethod{
	kratosapi.SessionAuthenticationMethodMethodTotp, kratosapi.SessionAuthenticationMethodMethodLookupSecret,
}

// SecondFactorFresh는 session이 AAL2이고 now에서 SecondFactorMaxAge 안에 마친 2단계 인증(totp, lookup_secret)이
// 있는지다.
func SecondFactorFresh(session *kratosapi.Session, now time.Time) bool {
	if session == nil || value(session.AuthenticatorAssuranceLevel) != kratosapi.Aal2 {
		return false
	}
	for _, m := range value(session.AuthenticationMethods) {
		if slices.Contains(secondFactorMethods, value(m.Method)) && m.CompletedAt != nil &&
			now.Sub(*m.CompletedAt) <= SecondFactorMaxAge {
			return true
		}
	}
	return false
}
