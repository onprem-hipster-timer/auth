package urlclient_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// session은 level의 세션이고, method를 ago 전에 마친 인증 방법 하나가 있다.
func session(level kratosapi.AuthenticatorAssuranceLevel, method kratosapi.SessionAuthenticationMethodMethod, ago time.Duration) *kratosapi.Session {
	at := time.Now().Add(-ago)
	return &kratosapi.Session{
		AuthenticatorAssuranceLevel: &level,
		AuthenticationMethods:       &[]kratosapi.SessionAuthenticationMethod{{Method: &method, CompletedAt: &at}},
	}
}

func TestSecondFactorDone(t *testing.T) {
	totp, lookup := kratosapi.SessionAuthenticationMethodMethodTotp, kratosapi.SessionAuthenticationMethodMethodLookupSecret
	cases := []struct {
		name string
		s    *kratosapi.Session
		want bool
	}{
		{"오래전에 TOTP를 마친 AAL2 세션은 인정한다", session(kratosapi.Aal2, totp, 720*time.Hour), true},
		{"오래전에 복구 코드를 쓴 AAL2 세션은 인정한다", session(kratosapi.Aal2, lookup, 720*time.Hour), true},
		{"TOTP가 있는 AAL1 세션은 인정하지 않는다", session(kratosapi.Aal1, totp, 0), false},
		{"webauthn만 있는 AAL2 세션은 인정하지 않는다", session(kratosapi.Aal2, kratosapi.SessionAuthenticationMethodMethodWebauthn, 0), false},
		{"세션이 없으면 인정하지 않는다", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, urlclient.SecondFactorDone(c.s))
		})
	}
}
