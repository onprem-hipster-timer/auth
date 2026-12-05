package extproc

import (
	"fmt"

	"github.com/onprem-hipster-timer/auth/internal/adapter/mailhook"
	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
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
	rateLimit, err := envFlag(envvar.RateLimitEnabled)
	if err != nil {
		return nil, err
	}
	s.Rules.LimitIdentifiers = rateLimit
	guest, err := envFlag(envvar.GuestEnabled)
	if err != nil {
		return nil, err
	}
	if guest {
		if envvar.TurnstileSecretKey.Value() == "" {
			return nil, fmt.Errorf("%s=true에는 %s 값이 필요함", envvar.GuestEnabled.Name, envvar.TurnstileSecretKey.Name)
		}
		s.Rules.Guest = &policy.Guest{
			SchemaID:  envvar.GuestSchemaID.Value(),
			Turnstile: turnstile.New(envvar.TurnstileVerifyURL.Value(), envvar.TurnstileSecretKey.Value()),
		}
	}
	clientIDs, err := envFlag(envvar.ClientIDMetadataEnabled)
	if err != nil {
		return nil, err
	}
	if err := oauthflow.CheckResolverURL(envvar.ClientIDMetadataResolver.Value()); err != nil {
		return nil, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.ClientIDMetadataResolver.Name, err)
	}
	settings, err := clientconfig.FromEnv()
	if err != nil {
		return nil, err
	}
	if clientIDs {
		s.ClientIDs = oauthflow.NewLocal(settings)
	}
	hook, err := mailhook.New(envvar.MailSubmitHookURL.Value(), envvar.MailSubmitHookHeader.Value())
	if err != nil {
		return nil, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.MailSubmitHookHeader.Name, err)
	}
	s.Courier = hook
	return s, nil
}

// envFlag는 환경 변수 v를 envvar.Var.Bool로 읽는다.
func envFlag(v envvar.Var) (bool, error) {
	enabled, err := v.Bool()
	if err != nil {
		return false, fmt.Errorf("%s를 읽을 수 없음: %w", v.Name, err)
	}
	return enabled, nil
}
