package urlclient_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// session은 level의 세션이고, method를 now에서 ago 전에 마친 인증 방법 하나가 있다.
func session(level kratosapi.AuthenticatorAssuranceLevel, method kratosapi.SessionAuthenticationMethodMethod, now time.Time, ago time.Duration) *kratosapi.Session {
	at := now.Add(-ago)
	return &kratosapi.Session{
		AuthenticatorAssuranceLevel: &level,
		AuthenticationMethods:       &[]kratosapi.SessionAuthenticationMethod{{Method: &method, CompletedAt: &at}},
	}
}

func TestSecondFactorFresh(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	totp, lookup := kratosapi.SessionAuthenticationMethodMethodTotp, kratosapi.SessionAuthenticationMethodMethodLookupSecret
	cases := []struct {
		name string
		s    *kratosapi.Session
		want bool
	}{
		{"정확히 상한 전에 TOTP를 마친 AAL2 세션은 인정한다", session(kratosapi.Aal2, totp, now, urlclient.SecondFactorMaxAge), true},
		{"정확히 상한 전에 복구 코드를 쓴 AAL2 세션은 인정한다", session(kratosapi.Aal2, lookup, now, urlclient.SecondFactorMaxAge), true},
		{"상한보다 1초 전에 TOTP를 마친 AAL2 세션은 인정하지 않는다", session(kratosapi.Aal2, totp, now, urlclient.SecondFactorMaxAge+time.Second), false},
		{"방금 TOTP를 마친 AAL1 세션은 인정하지 않는다", session(kratosapi.Aal1, totp, now, 0), false},
		{"방금 webauthn을 마친 AAL2 세션은 인정하지 않는다", session(kratosapi.Aal2, kratosapi.SessionAuthenticationMethodMethodWebauthn, now, 0), false},
		{"세션이 없으면 인정하지 않는다", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, urlclient.SecondFactorFresh(c.s, now))
		})
	}
}
