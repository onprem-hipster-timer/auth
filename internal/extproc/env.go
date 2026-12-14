package extproc

import (
	"fmt"

	"github.com/onprem-hipster-timer/auth/internal/adapter/mailhook"
	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// ServerFromEnv는 policy 서비스 환경 변수(envvar.Policy)로 만든 Server다. Rules.Sessions는 설정하지 않는다. 값을 사용할 수 없으면 이유를
// 한 줄로 적은 오류를 반환한다. policy 서비스의 시작과 설정 생성(cmd/policy config)의 검사가 함께 사용한다.
func ServerFromEnv() (*Server, error) {
	s := &Server{}
	if envvar.AuthPublicURL.Value() == "" {
		return nil, fmt.Errorf("%s 값이 필요함", envvar.AuthPublicURL.Name)
	}
	// Hydra의 issuer(urls.self.issuer)는 AUTH_PUBLIC_URL 뒤에 /를 붙인 값이다(deploy/compose.yaml의 URLS_SELF_ISSUER)
	s.Issuer = envvar.AuthPublicURL.Value() + "/"
	rateLimit, err := envvar.Flag(envvar.RateLimitEnabled)
	if err != nil {
		return nil, err
	}
	s.Rules.LimitIdentifiers = rateLimit
	if err := verificationFromEnv(&s.Rules); err != nil {
		return nil, err
	}
	clientIDs, err := oauthflow.FromEnv(s.Issuer)
	if err != nil {
		return nil, err
	} else if clientIDs != nil {
		s.ClientIDs = clientIDs
	}
	hook, err := mailhook.New(envvar.MailSubmitHookURL.Value(), envvar.MailSubmitHookHeader.Value())
	if err != nil {
		return nil, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.MailSubmitHookHeader.Name, err)
	}
	s.Courier = hook
	return s, nil
}

// verificationFromEnv는 게스트 규칙, 2단계 인증 규칙과 Turnstile 확인을 rules에 둔다. TURNSTILE_SECRET_KEY가 있으면 언제나
// Turnstile을 둔다. 함께 켜야 하는 설정은 envvar.CheckRequired가 검사한다.
func verificationFromEnv(rules *policy.Rules) error {
	guest, err := envvar.Flag(envvar.GuestEnabled)
	if err != nil {
		return err
	}
	if rules.SecondFactor, err = envvar.Flag(envvar.SecondFactorEnabled); err != nil {
		return err
	}
	if err := envvar.CheckRequired(); err != nil {
		return err
	}
	if secret := envvar.TurnstileSecretKey.Value(); secret != "" {
		rules.Turnstile = turnstile.New(envvar.TurnstileVerifyURL.Value(), secret)
	}
	if guest {
		rules.Guest = &policy.Guest{SchemaID: envvar.GuestSchemaID.Value()}
	}
	return nil
}
