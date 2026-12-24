// Package envvar는 policy 이미지(cmd/policy)가 읽는 환경 변수다. 문서의 환경 변수 표(cmd/docgen)도 이 목록에서 생성한다.
package envvar

import (
	"errors"
	"os"
	"strconv"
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
	RateLimitEnabled = Var{
		Name:    "RATE_LIMIT_ENABLED",
		Default: "true",
		Effect:  "클라이언트 IP별, 식별자별 요청 제한 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 해석할 수 없는 값이면 실행되지 않는다",
	}
	// 요청 제한 횟수와 집계 기간의 Default는 envoyconfig.DefaultRateLimit과 같다.
	RateLimitPerIP = Var{
		Name:    "RATE_LIMIT_PER_IP",
		Default: "60",
		Effect: "Envoy가 클라이언트 IP 단위로 세는 요청 제한의 허용 횟수. 메서드와 상관없이 IP마다 이 횟수까지 연달아 받고, " +
			"집계 기간마다 이 횟수만큼 고르게 다시 채운다. " + positiveIntEffect,
	}
	RateLimitPerIdentifier = Var{
		Name:    "RATE_LIMIT_PER_IDENTIFIER",
		Default: "5",
		Effect: "Envoy가 메서드, 제출 경로, 식별자 단위로 세는 요청 제한의 허용 횟수. 클라이언트 IP와 상관없이 같은 식별자를 " +
			"함께 센다. 식별자마다 이 횟수까지 연달아 받고, 집계 기간마다 이 횟수만큼 고르게 다시 채운다. " + positiveIntEffect,
	}
	RateLimitWindow = Var{
		Name:    "RATE_LIMIT_WINDOW_SECONDS",
		Default: "60",
		Effect:  "요청 제한의 집계 기간(초). 두 요청 제한에 함께 적용한다. " + positiveIntEffect,
	}
	GuestEnabled = Var{
		Name:    "GUEST_ENABLED",
		Default: off,
		Effect:  "게스트 기능 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 해석할 수 없는 값이면 실행되지 않는다",
	}
	GuestSchemaID = Var{
		Name:    "KRATOS_GUEST_SCHEMA_ID",
		Default: "guest",
		Effect:  "게스트 계정의 Kratos identity schema id",
	}
	TurnstileSecretKey = Var{
		Name: "TURNSTILE_SECRET_KEY",
		Effect: "Turnstile siteverify에 전송하는 비밀 키. 설정하면 게스트 요청과 2단계 인증 제출의 `X-Turnstile-Token`을 " +
			"확인한다. 게스트 기능이나 2단계 인증을 켠 상태에서 설정하지 않으면 실행되지 않는다",
	}
	AuthPublicURL = Var{
		Name: "AUTH_PUBLIC_URL",
		Effect: "클라이언트가 접속하는 외부 주소. Hydra의 issuer는 이 값 뒤에 `/`를 붙인 값이다. policy 서비스는 Hydra가 클라이언트에 " +
			"보내는 인가 응답에 이 issuer를 `iss`로 추가한다. 설정하지 않으면 실행되지 않는다",
	}
	TurnstileVerifyURL = Var{
		Name:    "TURNSTILE_VERIFY_URL",
		Default: "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		Effect: "Turnstile 토큰을 검증하는 siteverify 주소. `TURNSTILE_SECRET_KEY`를 설정했을 때만 사용한다. 시작 시 검증하지 " +
			"않는다. 연결할 수 없는 주소이면 확인할 요청마다 `verification_unavailable`로 응답하고 " +
			"`Turnstile 확인 실패` 로그를 남긴다",
	}
)

// policy 이미지가 Envoy 설정과 Kratos 추가 설정을 생성할 때(cmd/policy config) 읽는 환경 변수.
var (
	OriginHeaderName = Var{
		Name: "ORIGIN_HEADER_NAME",
		Effect: "Envoy가 모든 요청에 요구하는 헤더의 이름. 설정하면 이 헤더의 값이 `" + "ORIGIN_HEADER_VALUE" + "`와 정확히 같지 않은 요청에 " +
			"policy 서비스를 호출하지 않고 403으로 응답하며(`/health/alive`, `/health/ready` 제외), Kratos와 Hydra로 전달하기 전에 이 헤더를 제거한다. " +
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
		Effect: "관리 경로의 토큰 서명을 확인할 JWKS 주소(http 또는 https). Envoy가 관리 경로 요청의 토큰을 확인할 때 받아 " +
			"10분 동안 보관하고, 받지 못하면 그 요청에 401로 응답한다. " +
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
			"`/settings/oidc`를 붙여 POST로 호출하며, 요청의 `Authorization` 헤더는 auth가 발급한 액세스 토큰(`Bearer`)이다. " +
			"`KRATOS_HOOK_AUDIENCE`와 함께 설정해야 하며 설정하지 않으면 훅을 호출하지 않는다. 설정하면 `/health/alive`와 " +
			"`/health/ready`는 hook-client도 확인한다. 사용자 정보, 쿼리 문자열이 없는 http, https 주소가 아니면 실행되지 않는다",
	}
	KratosHookAudience = Var{
		Name: "KRATOS_HOOK_AUDIENCE",
		Effect: "훅 요청 토큰의 aud. 애플리케이션 API가 검증하는 audience와 다른 값을 지정한다. `KRATOS_HOOK_URL`을 설정하고 " +
			"이 값을 비워 두거나, 공백이 있는 값이면 실행되지 않는다",
	}
	KratosHookClientID = Var{
		Name:    "KRATOS_HOOK_CLIENT_ID",
		Default: "kratos-hook",
		Effect: "훅 요청 토큰을 발급받는 Hydra OAuth 2.0 클라이언트의 id이자 토큰의 sub. 영문자, 숫자, `.`, `_`, `-`가 아닌 " +
			"문자가 있으면 실행되지 않는다",
	}
	TrustedProxyHops = Var{
		Name:    "TRUSTED_PROXY_HOPS",
		Default: "0",
		Effect: "Envoy 앞에서 `X-Forwarded-For`에 연결한 상대의 주소를 덧붙이는 프록시의 수. Envoy가 `X-Forwarded-For`를 " +
			"오른쪽부터 세어 1이면 맨 오른쪽 항목, 2이면 그 왼쪽 항목을 클라이언트 주소로 사용한다(요청 제한, 접근 로그). " +
			"예: 1이면 `1.1.1.1, 203.0.113.7`에서 `203.0.113.7`. 항목이 이 수보다 적거나 그 항목이 IP 하나가 아니면 Envoy에 " +
			"연결한 상대의 주소를 사용한다. 0이면 `X-Forwarded-For`를 읽지 않고 Envoy에 연결한 상대의 주소를 사용한다. " +
			"Envoy에는 이 수만큼의 프록시를 거쳐서만 연결할 수 있어야 한다. 0부터 10까지의 정수가 아니면 실행되지 않는다",
	}
	CORSAllowedOrigins = Var{
		Name: "CORS_ALLOWED_ORIGINS",
		Effect: "교차 출처 요청을 허용할 출처(쉼표로 구분, 예: `https://app.example.com`). 설정하면 Envoy가 허용한 출처의 " +
			"사전 요청(preflight)에 직접 응답하고 Kratos, Hydra 경로의 모든 응답에 CORS 헤더를 추가한다. " +
			"설정하지 않으면 CORS 헤더를 추가하지 않는다. `스킴://호스트[:포트]` 형식이 아닌 항목이나 빈 항목이 있으면 실행되지 않는다",
	}
)

// Policy는 policy 서비스가 읽는 환경 변수 전부다.
var Policy = []Var{
	MailSubmitHookURL,
	MailSubmitHookHeader,
	RateLimitEnabled,
	GuestEnabled,
	SecondFactorEnabled,
	GuestSchemaID,
	TurnstileSecretKey,
	TurnstileVerifyURL,
	AuthPublicURL,
	ClientIDMetadataEnabled, ClientIDMetadataResolver, ClientIDMetadataNewDomainResolver,
	ClientIDMetadataTrustedClients, ClientIDMetadataReadScope, ClientIDMetadataWriteScope, ClientIDMetadataOptInScopes,
	ClientIDMetadataResources,
}

// Config는 policy 이미지가 Envoy 설정과 Kratos 추가 설정을 생성할 때(cmd/policy config) 읽는 환경 변수 전부다.
var Config = []Var{
	TrustedProxyHops,
	RateLimitEnabled,
	RateLimitPerIP,
	RateLimitPerIdentifier,
	RateLimitWindow,
	OriginHeaderName,
	OriginHeaderValue,
	CORSAllowedOrigins,
	AdminListen,
	AdminJWTIssuer,
	AdminJWTJWKSURI,
	AdminJWTAudience,
	AdminJWTSubjects,
	KratosHookURL,
	KratosHookAudience,
	KratosHookClientID,
	GuestSchemaID,
	SecondFactorEnabled,
	ClientIDMetadataEnabled, ClientIDMetadataProxy, ClientIDMetadataResolver, ClientIDMetadataNewDomainResolver,
	ClientIDMetadataReadScope, ClientIDMetadataWriteScope, ClientIDMetadataOptInScopes, HealthReadyTimeout,
}

// Value는 환경 변수의 값이다. 없거나 비었으면 Default다. deploy/compose.yaml의 ${이름:-기본값}과 같고, 빈 값을 그대로 넘기는
// 배포(Kubernetes의 Secret)에서도 같은 값을 읽는다.
func (v Var) Value() string {
	if value := os.Getenv(v.Name); value != "" {
		return value
	}
	return v.Default
}

// Bool은 환경 변수를 strconv.ParseBool로 읽는다. 없거나 비었으면 Default를 읽는다.
func (v Var) Bool() (bool, error) {
	return strconv.ParseBool(v.Value())
}

// PositiveInt는 환경 변수를 10진 정수로 읽는다. 없거나 비었으면 Default를 읽는다. 1보다 작으면 오류를 반환한다.
func (v Var) PositiveInt() (int, error) {
	value := v.Value()
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}
	if n < 1 {
		return 0, errors.New("1보다 작은 값: " + value)
	}
	return n, nil
}
