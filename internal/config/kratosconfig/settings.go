package kratosconfig

import (
	"net"
	"strconv"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// DefaultSchemaID는 회원 identity schema의 id다(deploy/kratos/kratos.yml의 identity.default_schema_id).
const DefaultSchemaID = "default"

// identity schema 파일. deploy/compose.yaml이 deploy/kratos를 Kratos 컨테이너의 /etc/config/kratos에 연결한다.
const (
	defaultSchemaURL = "file:///etc/config/kratos/identity.schema.json"
	guestSchemaURL   = "file:///etc/config/kratos/guest.schema.json"
)

// ComposeEnvironment는 deploy/compose.yaml의 kratos 서비스가 environment로 넣는 Kratos 변수 이름이다.
var ComposeEnvironment = []string{
	"DSN",
	"SERVE_PUBLIC_BASE_URL",
	"SELFSERVICE_DEFAULT_BROWSER_RETURN_URL",
	"SELFSERVICE_FLOWS_LOGIN_UI_URL",
	"SELFSERVICE_FLOWS_REGISTRATION_UI_URL",
	"SELFSERVICE_FLOWS_VERIFICATION_UI_URL",
	"SELFSERVICE_FLOWS_RECOVERY_UI_URL",
	"SELFSERVICE_FLOWS_SETTINGS_UI_URL",
	"SELFSERVICE_FLOWS_ERROR_UI_URL",
	"SECRETS_DEFAULT",
	"SECRETS_COOKIE",
	"SECRETS_CIPHER",
	"COURIER_SMTP_CONNECTION_URI",
}

// EnvironmentKeys는 ComposeEnvironment의 변수마다 같은 설정을 가리키는 Kratos 설정 키다. config는 deploy/compose.yaml이 environment로
// 넣는 값을 이 키에 둔 환경 파일(/config/kratos-environment.json)도 쓰고, deploy/kubernetes의 Kratos는 그 파일을 읽는다.
var EnvironmentKeys = map[string]string{
	"DSN":                                    "dsn",
	"SERVE_PUBLIC_BASE_URL":                  "serve.public.base_url",
	"SELFSERVICE_DEFAULT_BROWSER_RETURN_URL": "selfservice.default_browser_return_url",
	"SELFSERVICE_FLOWS_LOGIN_UI_URL":         "selfservice.flows.login.ui_url",
	"SELFSERVICE_FLOWS_REGISTRATION_UI_URL":  "selfservice.flows.registration.ui_url",
	"SELFSERVICE_FLOWS_VERIFICATION_UI_URL":  "selfservice.flows.verification.ui_url",
	"SELFSERVICE_FLOWS_RECOVERY_UI_URL":      "selfservice.flows.recovery.ui_url",
	"SELFSERVICE_FLOWS_SETTINGS_UI_URL":      "selfservice.flows.settings.ui_url",
	"SELFSERVICE_FLOWS_ERROR_UI_URL":         "selfservice.flows.error.ui_url",
	"SECRETS_DEFAULT":                        "secrets.default",
	"SECRETS_COOKIE":                         "secrets.cookie",
	"SECRETS_CIPHER":                         "secrets.cipher",
	"COURIER_SMTP_CONNECTION_URI":            "courier.smtp.connection_uri",
}

// Together는 함께, 같은 값으로 바꿔야 하는 설정 키의 짝이다. 계정 복구 플로우는 메일로 보낸 코드와 같은 시간 동안 유효하다.
var Together = [][2]string{{"selfservice.flows.recovery.lifespan", "selfservice.methods.code.config.lifespan"}}

// settings는 policy 서비스와 인가 서비스가 기대는 Kratos 설정이다. 키는 점으로 구분한 Kratos 설정 키다.
func settings(h Hooks) (map[string]any, error) {
	hooks, err := hookLists(h)
	if err != nil {
		return nil, err
	}
	schemas := []map[string]any{{"id": DefaultSchemaID, urlKey: defaultSchemaURL}}
	if h.SchemaID != "" {
		// policy 서비스의 게스트 규칙과 훅은 이 id의 identity를 게스트로 본다(envvar.GuestSchemaID)
		schemas = append(schemas, map[string]any{"id": h.SchemaID, urlKey: guestSchemaURL})
	}
	flat := map[string]any{
		// Envoy와 policy 서비스가 부르는 공개 API, Envoy의 관리 경로와 인가 서비스가 부르는 관리 API
		"serve.public.host": layout.KratosHost,
		"serve.public.port": layout.KratosPort,
		"serve.admin.host":  layout.KratosAdminHost,
		"serve.admin.port":  layout.KratosAdminPort,
		// 브라우저 로그인 플로우가 login_challenge로 시작되면 로그인 성공 뒤 Hydra의 로그인 요청을 수락한다
		"oauth2_provider." + urlKey: "http://" + net.JoinHostPort(layout.HydraAdminHost, strconv.Itoa(layout.HydraAdminPort)),
		"identity.schemas":          schemas,
		// 회원은 회원 schema로 가입한다. 게스트 규칙은 schema id로 게스트를 가린다
		"identity.default_schema_id": DefaultSchemaID,
		// policy 서비스는 복구 코드로 만든 세션(code_recovery)의 비밀번호 변경만 넘기고, 이메일 인증 링크의 쿼리 문자열은 code만 넘긴다
		"selfservice.flows.recovery.use":     "code",
		"selfservice.flows.verification.use": "code",
		// API 플로우 계정 복구 응답의 continue_with에 세션 토큰과 설정 플로우를 담는다. 끄면 복구 코드 제출이 422로 실패한다
		"feature_flags.use_continue_with_transitions": true,
		// 계정 복구 플로우는 email을 받는 상태로 시작한다. 복구할 주소를 고르는 단계의 필드는 policy 서비스가 받지 않는다
		"feature_flags.choose_recovery_address": false,
	}
	if h.SecondFactor {
		for key, value := range secondFactorSettings {
			flat[key] = value
		}
	}
	// 훅 목록은 HookPoints가 정한다
	for key, list := range hooks {
		flat[key] = list
	}
	// Envoy, policy 서비스, 인가 서비스는 두 API를 평문 HTTP로 부른다. Kratos는 인증서와 키가 있으면 TLS로 받으므로 비워 둔다
	for _, listener := range []string{"public", "admin"} {
		for _, part := range []string{"cert", "key"} {
			for _, source := range []string{"path", "base64"} {
				flat["serve."+listener+".tls."+part+"."+source] = ""
			}
		}
	}
	config := map[string]any{}
	for key, value := range flat {
		setPath(config, key, value)
	}
	return config, nil
}

// secondFactorSettings는 2단계 인증을 켜면(Hooks.SecondFactor) 더하는 설정이다. 2단계 인증은 TOTP와 복구 코드(lookup_secret)이고,
// 등록한 identity의 세션은 2단계 인증을 마친 뒤에만 whoami와 설정 변경에 쓸 수 있다(Kratos의 기본값이지만 policy 서비스와 인가
// 서비스가 이 동작에 기댄다).
var secondFactorSettings = map[string]any{
	"selfservice.methods.totp.enabled":          true,
	"selfservice.methods.lookup_secret.enabled": true,
	"session.whoami.required_aal":               "highest_available",
	"selfservice.flows.settings.required_aal":   "highest_available",
}

// setPath는 config의 key(점으로 구분한 키) 자리에 value를 둔다. 중간 객체가 없으면 만든다.
func setPath(config map[string]any, key string, value any) {
	parts := strings.Split(key, ".")
	node := config
	for _, part := range parts[:len(parts)-1] {
		next, ok := node[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			node[part] = next
		}
		node = next
	}
	node[parts[len(parts)-1]] = value
}
