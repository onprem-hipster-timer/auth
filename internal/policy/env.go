package policy

import (
	"os"
	"strconv"
)

// EnvVar는 policy 서비스(cmd/policy)가 읽는 환경 변수다. Default는 변수가 없을 때 쓰는 값이다.
type EnvVar struct {
	Name, Default, Effect string
}

// policy 서비스가 읽는 환경 변수.
var (
	MailSubmitHookURLEnv = EnvVar{
		Name: "MAIL_SUBMIT_HOOK_URL",
		Effect: "메일 발송이 필요한 요청이 성공했을 때 POST 요청(본문 `{}`)을 보낼 URL. 설정하지 않으면 호출하지 않는다. " +
			"시작 시 검증하지 않는다. 연결할 수 없거나 2xx 이외의 응답이 오면 `메일 제출 훅 요청 실패` 로그를 남기며 " +
			"클라이언트 응답에는 영향이 없다",
	}
	MailSubmitHookHeaderEnv = EnvVar{
		Name:   "MAIL_SUBMIT_HOOK_HEADER",
		Effect: "메일 제출 훅 요청에 추가할 헤더(`이름: 값` 형식). 설정하지 않으면 추가하지 않는다. 형식이 잘못되면 실행되지 않는다",
	}
	ClientIPHeaderEnv = EnvVar{
		Name: "CLIENT_IP_HEADER",
		Effect: "클라이언트 주소가 담긴 요청 헤더의 이름. 요청 제한과 접근 기록에서 이 헤더의 값을 클라이언트 주소로 사용한다. " +
			"값이 쉼표로 구분되어 있으면 마지막 항목을 사용한다. 설정하지 않으면 요청 헤더를 신뢰하지 않고 Envoy에 연결한 상대의 주소를 사용한다. " +
			"요청에 해당 헤더가 없거나 마지막 항목이 비어 있는 경우에도 마찬가지다. 헤더 이름으로 사용할 수 없는 값이면 실행되지 않는다",
	}
	KratosForwardHeadersEnv = EnvVar{
		Name: "KRATOS_FORWARD_HEADERS",
		Effect: "기본 목록 외에 Kratos로 추가 전달할 요청 헤더 이름(쉼표로 구분, 대소문자 구분 없음). " +
			"설정하지 않으면 기본 목록만 전달한다. 헤더 이름으로 사용할 수 없는 값, 가상 헤더, hop-by-hop 헤더, " +
			"빈 항목이 포함되어 있으면 실행되지 않는다",
	}
	RateLimitEnabledEnv = EnvVar{
		Name:    "RATE_LIMIT_ENABLED",
		Default: "true",
		Effect:  "요청 제한 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 해석할 수 없는 값이면 실행되지 않는다",
	}
	GuestEnabledEnv = EnvVar{
		Name:    "GUEST_ENABLED",
		Default: "false",
		Effect:  "게스트 기능 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 해석할 수 없는 값이면 실행되지 않는다",
	}
	GuestSchemaIDEnv = EnvVar{
		Name:    "KRATOS_GUEST_SCHEMA_ID",
		Default: "guest",
		Effect:  "게스트 계정의 Kratos identity schema id. 게스트 기능을 활성화한 상태에서 빈 값으로 지정하면 실행되지 않는다",
	}
	TurnstileSecretKeyEnv = EnvVar{
		Name:   "TURNSTILE_SECRET_KEY",
		Effect: "Turnstile siteverify에 전송하는 비밀 키. 게스트 기능을 활성화한 상태에서 설정하지 않으면 실행되지 않는다",
	}
	TurnstileVerifyURLEnv = EnvVar{
		Name:    "TURNSTILE_VERIFY_URL",
		Default: "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		Effect: "Turnstile 토큰을 검증하는 siteverify 주소. 게스트 기능을 활성화했을 때만 사용한다. 시작 시 검증하지 않는다. " +
			"연결할 수 없는 주소이면 게스트 요청마다 `guest_verification_unavailable`로 응답하고 " +
			"`Turnstile 확인 실패` 로그를 남긴다",
	}
)

// EnvVars는 policy 서비스가 읽는 환경 변수 전부다.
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

// Value는 환경 변수의 값이다. 없으면 Default다(빈 값으로 두면 빈 값이다).
func (v EnvVar) Value() string {
	if value, ok := os.LookupEnv(v.Name); ok {
		return value
	}
	return v.Default
}

// Bool은 환경 변수를 strconv.ParseBool로 읽는다. 없거나 비었으면 Default를 읽는다.
func (v EnvVar) Bool() (bool, error) {
	value := os.Getenv(v.Name)
	if value == "" {
		value = v.Default
	}
	return strconv.ParseBool(value)
}
