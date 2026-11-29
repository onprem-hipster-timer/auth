package policy

import (
	"os"
	"strconv"
)

// EnvVar 는 policy 서비스(cmd/policy)가 읽는 환경 변수다. Default는 변수가 없을 때 쓰는 값이다.
type EnvVar struct {
	Name, Default, Effect string
}

// policy 서비스가 읽는 환경 변수.
var (
	MailSubmitHookURLEnv = EnvVar{
		Name: "MAIL_SUBMIT_HOOK_URL",
		Effect: "메일 제출이 성공할 때 본문 `{}`인 POST를 보낼 URL. 없거나 비어 있으면 보내지 않는다. " +
			"시작할 때 확인하지 않는다. 닿지 않거나 2xx가 아니면 메일 제출이 성공할 때마다 `메일 제출 훅 요청 실패` 로그가 남고 응답은 그대로 나간다",
	}
	MailSubmitHookHeaderEnv = EnvVar{
		Name:   "MAIL_SUBMIT_HOOK_HEADER",
		Effect: "메일 제출 훅 요청에 붙일 헤더(`이름: 값`). 없거나 비어 있으면 붙이지 않는다. 콜론이나 이름이 없으면 시작하지 않는다",
	}
	ClientIPHeaderEnv = EnvVar{
		Name: "CLIENT_IP_HEADER",
		Effect: "클라이언트 주소를 담은 요청 헤더 이름. 요청 한도와 접근 기록이 그 헤더 값을 클라이언트 주소로 쓰고, 값에 쉼표가 있으면 마지막 항목을 쓴다. " +
			"없거나 비어 있으면 어떤 헤더도 믿지 않고 Envoy에 연결한 쪽 주소를 쓴다. 설정했는데 요청에 그 헤더가 없거나 마지막 항목이 비면 연결한 쪽 주소를 쓴다. " +
			"헤더 이름으로 쓸 수 없는 값이면 시작하지 않는다",
	}
	KratosForwardHeadersEnv = EnvVar{
		Name: "KRATOS_FORWARD_HEADERS",
		Effect: "기본 목록에 더해 Kratos로 넘길 요청 헤더 이름(쉼표로 나눔, 대소문자 구분 없음). 없거나 비어 있으면 기본 목록만 넘긴다. " +
			"헤더 이름이 아니거나 가상 헤더·hop-by-hop 헤더이거나 빈 항목이 있으면 시작하지 않는다",
	}
	RateLimitEnabledEnv = EnvVar{
		Name:    "RATE_LIMIT_ENABLED",
		Default: "true",
		Effect:  "요청 한도를 셀지. `strconv.ParseBool`로 읽고, 없거나 비어 있으면 기본값이다. 읽을 수 없는 값이면 시작하지 않는다",
	}
	GuestEnabledEnv = EnvVar{
		Name:    "GUEST_ENABLED",
		Default: "false",
		Effect:  "게스트 규칙을 켤지. `strconv.ParseBool`로 읽고, 없거나 비어 있으면 기본값이다. 읽을 수 없는 값이면 시작하지 않는다",
	}
	GuestSchemaIDEnv = EnvVar{
		Name:    "KRATOS_GUEST_SCHEMA_ID",
		Default: "guest",
		Effect:  "게스트 규칙을 켰을 때 게스트로 보는 Kratos identity schema id. 없으면 기본값이다. 게스트 규칙을 켰는데 빈 값으로 두면 시작하지 않는다",
	}
	TurnstileSecretKeyEnv = EnvVar{
		Name:   "TURNSTILE_SECRET_KEY",
		Effect: "게스트 규칙을 켰을 때 Turnstile siteverify에 보내는 비밀 키. 기본값이 없다. 게스트 규칙을 켰는데 없거나 비어 있으면 시작하지 않는다",
	}
	TurnstileVerifyURLEnv = EnvVar{
		Name:    "TURNSTILE_VERIFY_URL",
		Default: "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		Effect: "게스트 규칙을 켰을 때 Turnstile 토큰을 확인하는 siteverify 주소. 없으면 기본값이다. 시작할 때 확인하지 않는다. " +
			"닿지 않는 주소면 게스트 제출마다 `guest_verification_unavailable`로 답하고 `Turnstile 확인 실패` 로그가 남는다",
	}
)

// EnvVars 는 policy 서비스가 읽는 환경 변수 전부다.
var EnvVars = []EnvVar{
	MailSubmitHookURLEnv,
	MailSubmitHookHeaderEnv,
	ClientIPHeaderEnv,
	KratosForwardHeadersEnv,
	RateLimitEnabledEnv,
	GuestEnabledEnv,
	GuestSchemaIDEnv,
	TurnstileSecretKeyEnv,
	TurnstileVerifyURLEnv,
}

// Value 는 환경 변수의 값이다. 없으면 Default다(빈 값으로 두면 빈 값이다).
func (v EnvVar) Value() string {
	if value, ok := os.LookupEnv(v.Name); ok {
		return value
	}
	return v.Default
}

// Bool 은 환경 변수를 strconv.ParseBool로 읽는다. 없거나 비었으면 Default를 읽는다.
func (v EnvVar) Bool() (bool, error) {
	value := os.Getenv(v.Name)
	if value == "" {
		value = v.Default
	}
	return strconv.ParseBool(value)
}
