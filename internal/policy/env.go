package policy

// EnvVar는 policy 서비스(cmd/policy)가 읽는 환경 변수다. Default는 변수가 없을 때 쓰는 값이다
type EnvVar struct {
	Name, Default, Effect string
}

// policy 서비스가 읽는 환경 변수
var (
	CourierJobEnv = EnvVar{
		Name:   "KRATOS_COURIER_JOB",
		Effect: "Cloud Run 잡 이름(예: `projects/<project>/locations/<region>/jobs/kratos-courier`). 있으면 메일 제출이 성공할 때 그 잡의 실행을 요청한다. 비어 있으면 요청하지 않는다",
	}
	RateLimitEnabledEnv = EnvVar{
		Name:    "RATE_LIMIT_ENABLED",
		Default: "true",
		Effect:  "`strconv.ParseBool`로 읽는다. false면 요청 한도를 세지 않는다. 비어 있으면 기본값이고, 읽을 수 없는 값이면 시작하지 않는다",
	}
	GuestEnabledEnv = EnvVar{
		Name:    "GUEST_ENABLED",
		Default: "false",
		Effect:  "`strconv.ParseBool`로 읽는다. true면 게스트 규칙을 켠다. 비어 있으면 기본값이고, 읽을 수 없는 값이면 시작하지 않는다",
	}
	GuestSchemaIDEnv = EnvVar{
		Name:    "KRATOS_GUEST_SCHEMA_ID",
		Default: "guest",
		Effect:  "게스트 규칙을 켰을 때 게스트로 보는 Kratos identity schema id. 빈 값으로 두면 시작하지 않는다",
	}
	TurnstileSecretKeyEnv = EnvVar{
		Name:   "TURNSTILE_SECRET_KEY",
		Effect: "게스트 규칙을 켰을 때 Turnstile siteverify에 보내는 비밀 키. 게스트 규칙을 켰는데 비어 있으면 시작하지 않는다",
	}
	TurnstileVerifyURLEnv = EnvVar{
		Name:    "TURNSTILE_VERIFY_URL",
		Default: "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		Effect:  "게스트 규칙을 켰을 때 Turnstile 토큰을 확인하는 siteverify 주소",
	}
)

// EnvVars는 policy 서비스가 읽는 환경 변수 전부다
var EnvVars = []EnvVar{
	CourierJobEnv,
	RateLimitEnabledEnv,
	GuestEnabledEnv,
	GuestSchemaIDEnv,
	TurnstileSecretKeyEnv,
	TurnstileVerifyURLEnv,
}
