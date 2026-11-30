// Package envvar는 policy 이미지(cmd/policy)가 읽는 환경 변수다. 문서의 환경 변수 표(cmd/docgen)도 이 목록에서 생성한다.
package envvar

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const positiveIntEffect = "1 이상의 정수를 지정한다. 해석할 수 없거나 1보다 작은 값이면 실행되지 않는다"

// Var는 policy 서비스(cmd/policy)가 읽는 환경 변수다. Default는 변수가 없을 때 쓰는 값이다.
type Var struct {
	Name, Default, Effect string
}

// policy 서비스가 읽는 환경 변수.
var (
	MailSubmitHookURL = Var{
		Name: "MAIL_SUBMIT_HOOK_URL",
		Effect: "메일 발송이 필요한 요청이 성공했을 때 POST 요청(본문 `{}`)을 보낼 URL. 설정하지 않으면 호출하지 않는다. " +
			"시작 시 검증하지 않는다. 연결할 수 없거나 2xx 이외의 응답이 오면 `메일 제출 훅 요청 실패` 로그를 남기며 " +
			"클라이언트 응답에는 영향이 없다",
	}
	MailSubmitHookHeader = Var{
		Name:   "MAIL_SUBMIT_HOOK_HEADER",
		Effect: "메일 제출 훅 요청에 추가할 헤더(`이름: 값` 형식). 설정하지 않으면 추가하지 않는다. 형식이 잘못되면 실행되지 않는다",
	}
	ClientIPHeader = Var{
		Name: "CLIENT_IP_HEADER",
		Effect: "클라이언트 주소가 담긴 요청 헤더의 이름. 요청 제한과 접근 기록에서 이 헤더의 값을 클라이언트 주소로 사용한다. " +
			"값이 쉼표로 구분되어 있으면 마지막 항목을 사용한다. 설정하지 않으면 요청 헤더를 신뢰하지 않고 Envoy에 연결한 상대의 주소를 사용한다. " +
			"요청에 해당 헤더가 없거나 마지막 항목이 비어 있는 경우에도 마찬가지다. 헤더 이름으로 사용할 수 없는 값이면 실행되지 않는다",
	}
	KratosForwardHeaders = Var{
		Name: "KRATOS_FORWARD_HEADERS",
		Effect: "Kratos로 전달할 클라이언트 주소 헤더 이름(쉼표로 구분, 대소문자 구분 없음). Envoy는 " +
			strings.Join(layout.ClientAddressHeaders, ", ") + " 중 지정하지 않은 헤더를 Kratos로 가는 요청에서 제거한다. " +
			"설정하지 않으면 모두 제거한다. 이 목록에 없는 이름이나 빈 항목이 있으면 실행되지 않는다",
	}
	RateLimitEnabled = Var{
		Name:    "RATE_LIMIT_ENABLED",
		Default: "true",
		Effect:  "요청 제한 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 해석할 수 없는 값이면 실행되지 않는다",
	}
	// 요청 제한 횟수와 집계 기간의 Default는 policy.DefaultLimits와 같다.
	RateLimitPerIP = Var{
		Name:    "RATE_LIMIT_PER_IP",
		Default: "60",
		Effect:  "메서드, 클라이언트 IP 단위 요청 제한의 집계 기간당 허용 횟수. " + positiveIntEffect,
	}
	RateLimitPerIdentifier = Var{
		Name:    "RATE_LIMIT_PER_IDENTIFIER",
		Default: "5",
		Effect:  "메서드, 클라이언트 IP, 제출 경로, 식별자 단위 요청 제한의 집계 기간당 허용 횟수. " + positiveIntEffect,
	}
	RateLimitPerIdentity = Var{
		Name:    "RATE_LIMIT_PER_IDENTITY",
		Default: "10",
		Effect:  "메서드, 설정 변경 세션의 identity 단위 요청 제한의 집계 기간당 허용 횟수. " + positiveIntEffect,
	}
	RateLimitWindow = Var{
		Name:    "RATE_LIMIT_WINDOW_SECONDS",
		Default: "60",
		Effect:  "요청 제한의 집계 기간(초). 세 요청 제한에 함께 적용한다. " + positiveIntEffect,
	}
	GuestEnabled = Var{
		Name:    "GUEST_ENABLED",
		Default: "false",
		Effect:  "게스트 기능 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 해석할 수 없는 값이면 실행되지 않는다",
	}
	GuestSchemaID = Var{
		Name:    "KRATOS_GUEST_SCHEMA_ID",
		Default: "guest",
		Effect:  "게스트 계정의 Kratos identity schema id. 게스트 기능을 활성화한 상태에서 빈 값으로 지정하면 실행되지 않는다",
	}
	TurnstileSecretKey = Var{
		Name:   "TURNSTILE_SECRET_KEY",
		Effect: "Turnstile siteverify에 전송하는 비밀 키. 게스트 기능을 활성화한 상태에서 설정하지 않으면 실행되지 않는다",
	}
	TurnstileVerifyURL = Var{
		Name:    "TURNSTILE_VERIFY_URL",
		Default: "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		Effect: "Turnstile 토큰을 검증하는 siteverify 주소. 게스트 기능을 활성화했을 때만 사용한다. 시작 시 검증하지 않는다. " +
			"연결할 수 없는 주소이면 게스트 요청마다 `guest_verification_unavailable`로 응답하고 " +
			"`Turnstile 확인 실패` 로그를 남긴다",
	}
)

// policy 이미지가 Envoy 설정과 Kratos 추가 설정을 생성할 때(cmd/policy config) 읽는 환경 변수.
var (
	OriginHeaderName = Var{
		Name: "ORIGIN_HEADER_NAME",
		Effect: "Envoy가 모든 요청에 요구하는 헤더의 이름. 설정하면 이 헤더의 값이 `" + "ORIGIN_HEADER_VALUE" + "`와 정확히 같지 않은 요청에 " +
			"policy 서비스를 호출하지 않고 403으로 응답하며(`/healthz` 제외), Kratos와 Hydra로 전달하기 전에 이 헤더를 제거한다. " +
			"`ORIGIN_HEADER_VALUE`와 함께 설정해야 한다. 헤더 이름으로 사용할 수 없는 값이면 실행되지 않는다",
	}
	OriginHeaderValue = Var{
		Name: "ORIGIN_HEADER_VALUE",
		Effect: "`ORIGIN_HEADER_NAME` 헤더에 요구하는 값. `ORIGIN_HEADER_NAME`과 함께 설정해야 한다. " +
			"헤더 값으로 사용할 수 없는 값이면 실행되지 않는다",
	}
	AdminListen = Var{
		Name: "AUTH_ADMIN_LISTEN",
		Effect: "관리 리스너를 열 호스트 주소와 포트(예: 10.0.0.5:8081). 설정하면 Envoy가 관리 리스너(포트 8081)를 열고 " +
			"deploy/compose.yaml이 그 포트를 이 주소에 연결한다. 관리 리스너는 관리 경로 표의 요청만 Kratos 관리 API로 전달한다. " +
			"설정하지 않으면 관리 리스너를 열지 않는다",
	}
	AdminJWTIssuer = Var{
		Name: "ADMIN_JWT_ISSUER",
		Effect: "공개 리스너의 관리 경로가 요구하는 토큰의 iss. `ADMIN_JWT_ISSUER`, `ADMIN_JWT_JWKS_URI`, `ADMIN_JWT_AUDIENCE`, " +
			"`ADMIN_JWT_SUBJECTS`를 모두 설정하면 공개 리스너가 관리 경로 표의 요청을 토큰 확인 후 Kratos 관리 API로 전달한다. " +
			"일부만 설정하면 실행되지 않는다",
	}
	AdminJWTJWKSURI = Var{
		Name: "ADMIN_JWT_JWKS_URI",
		Effect: "관리 경로의 토큰 서명을 확인할 JWKS 주소(http 또는 https). Envoy가 시작할 때와 10분마다 받는다. " +
			"https 주소의 인증서는 Envoy 이미지의 CA 인증서로 확인한다. 주소 형식이 아니면 실행되지 않는다",
	}
	AdminJWTAudience = Var{
		Name:   "ADMIN_JWT_AUDIENCE",
		Effect: "관리 경로의 토큰 aud에 있어야 하는 값",
	}
	AdminJWTSubjects = Var{
		Name:   "ADMIN_JWT_SUBJECTS",
		Effect: "관리 경로를 호출할 수 있는 토큰의 sub(쉼표로 구분). 빈 항목이 있으면 실행되지 않는다",
	}
	KratosHookURL = Var{
		Name: "KRATOS_HOOK_URL",
		Effect: "Kratos가 게스트 identity의 로그인 직후와 설정 변경 저장 전에 호출할 애플리케이션 훅 주소의 기준(예: " +
			"`http://app:8000/internal/kratos/hooks`). 뒤에 `/login`, `/settings/profile`, `/settings/password`, " +
			"`/settings/oidc`를 붙여 POST로 호출한다. `KRATOS_HOOK_AUTHORIZATION`과 함께 설정해야 하며 " +
			"설정하지 않으면 훅을 호출하지 않는다. http, https 주소가 아니면 실행되지 않는다",
	}
	KratosHookAuthorization = Var{
		Name: "KRATOS_HOOK_AUTHORIZATION",
		Effect: "훅 요청의 Authorization 헤더 값(예: `Bearer <키>`). Kratos는 로그에 이 헤더의 값을 남기지 않는다. " +
			"헤더 값으로 사용할 수 없는 값이면 실행되지 않는다",
	}
	CORSAllowedOrigins = Var{
		Name: "CORS_ALLOWED_ORIGINS",
		Effect: "교차 출처 요청을 허용할 출처(쉼표로 구분, 예: `https://app.example.com`). 설정하면 Envoy가 허용한 출처의 " +
			"사전 요청(preflight)에 직접 응답하고 Kratos, Hydra 경로의 모든 응답에 CORS 헤더를 추가한다. " +
			"설정하지 않으면 CORS 헤더를 추가하지 않는다. `스킴://호스트[:포트]` 형식이 아닌 항목이나 빈 항목이 있으면 실행되지 않는다",
	}
)

// ConsentUIURL은 승인 서비스(cmd/policy consent)가 읽는 환경 변수다.
var ConsentUIURL = Var{
	Name: "CONSENT_UI_URL",
	Effect: "사용자 승인이 필요한 클라이언트의 인가 요청에서 브라우저를 보낼 승인 화면 주소(http 또는 https). 승인 서비스가 " +
		"쿼리 문자열에 `consent_challenge`를 추가해 이 주소로 303 응답한다. 설정하지 않으면 그런 인가 요청을 `access_denied`로 거부한다. " +
		"`skip_consent` 클라이언트의 인가 요청에는 사용하지 않는다. http, https 주소가 아니면 실행되지 않는다",
}

// Consent는 승인 서비스가 읽는 환경 변수 전부다.
var Consent = []Var{ConsentUIURL}

// Policy는 policy 서비스가 읽는 환경 변수 전부다.
var Policy = []Var{
	MailSubmitHookURL,
	MailSubmitHookHeader,
	ClientIPHeader,
	RateLimitEnabled,
	RateLimitPerIP,
	RateLimitPerIdentifier,
	RateLimitPerIdentity,
	RateLimitWindow,
	GuestEnabled,
	GuestSchemaID,
	TurnstileSecretKey,
	TurnstileVerifyURL,
}

// Config는 policy 이미지가 Envoy 설정과 Kratos 추가 설정을 생성할 때(cmd/policy config) 읽는 환경 변수 전부다.
var Config = []Var{
	OriginHeaderName,
	OriginHeaderValue,
	CORSAllowedOrigins,
	KratosForwardHeaders,
	AdminListen,
	AdminJWTIssuer,
	AdminJWTJWKSURI,
	AdminJWTAudience,
	AdminJWTSubjects,
	KratosHookURL,
	KratosHookAuthorization,
	GuestSchemaID,
}

// Value는 환경 변수의 값이다. 없으면 Default다(빈 값으로 두면 빈 값이다).
func (v Var) Value() string {
	if value, ok := os.LookupEnv(v.Name); ok {
		return value
	}
	return v.Default
}

// Bool은 환경 변수를 strconv.ParseBool로 읽는다. 없거나 비었으면 Default를 읽는다.
func (v Var) Bool() (bool, error) {
	return strconv.ParseBool(v.valueOrDefault())
}

// valueOrDefault는 환경 변수의 값이다. 없거나 비었으면 Default다.
func (v Var) valueOrDefault() string {
	if value := os.Getenv(v.Name); value != "" {
		return value
	}
	return v.Default
}

// PositiveInt는 환경 변수를 10진 정수로 읽는다. 없거나 비었으면 Default를 읽는다. 1보다 작으면 오류를 반환한다.
func (v Var) PositiveInt() (int, error) {
	value := v.valueOrDefault()
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}
	if n < 1 {
		return 0, errors.New("1보다 작은 값: " + value)
	}
	return n, nil
}
