package kratosconfig

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"slices"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// FlowWide는 method와 상관없이 플로우 뒤에 실행하는 훅 목록(after.hooks)을 가리키는 HookPoint.Method다.
const FlowWide = ""

// 여러 시점이 함께 쓰는 규칙. 각 규칙은 차례로 두는 Kratos 훅 이름이다. 새 method의 행도 같은 규칙을 쓴다.
var (
	// 인증한 주소가 있는 identity만 로그인한다.
	loginRequiresVerifiedAddress = []string{"require_verified_address"}
	// 자격 증명을 바꾸거나 계정을 복구하면 identity의 다른 세션을 모두 만료한다.
	credentialChangeRevokesSessions = []string{"revoke_active_sessions"}
	// 가입은 세션을 발급하지 않고 이메일 인증 플로우를 응답에 담는다.
	registrationShowsVerification = []string{"show_verification_ui"}
	// 가입하면 바로 세션을 발급한다.
	registrationIssuesSession = []string{"session"}
)

// 게스트 identity의 로그인과 설정 변경을 애플리케이션에 알리는 web hook.
var guestLogin = &WebHook{Path: "/login", Body: loginBody}

func guestSettings(method string) *WebHook {
	return &WebHook{Path: "/settings/" + method, Body: settingsBody}
}

// HookPoints는 Kratos가 login, registration, settings, recovery, verification 플로우 뒤에 훅을 실행하는 시점마다 config의
// 결정이다. 제출 경로가 받는 login, registration, settings의 method는 모두 행이 있어야 한다(cmd/policy의
// hookpoints_internal_test.go가 Kratos 명세와 비교한다). 관리하지 않는 시점은 추가 설정에 넣지 않는다.
var HookPoints = []HookPoint{
	// 비밀번호 로그인은 게스트면 애플리케이션에 알리고, 인증한 주소가 있어야 세션을 발급한다
	managed("login", "password", guestLogin, loginRequiresVerifiedAddress),
	// 비밀번호 외 로그인 method는 config가 정하지 않는다
	notManaged("login", "code"),
	notManaged("login", "lookup_secret"),
	notManaged("login", "oidc"),
	notManaged("login", "passkey"),
	notManaged("login", "totp"),
	notManaged("login", "webauthn"),
	// Kratos 설정에 이 method의 훅 목록이 없다
	notManaged("login", "identifier_first"),
	notManaged("login", "saml"),
	// method별 목록이 비었을 때 대신 쓰는 목록. 비워 두어 method별 훅과 Kratos의 기본 동작만 적용한다
	managed("login", FlowWide, nil),

	managed("registration", "password", nil, registrationShowsVerification),
	managed("registration", "oidc", nil, registrationIssuesSession),
	// 비밀번호, 소셜 로그인 외 가입 method는 config가 정하지 않는다
	notManaged("registration", "code"),
	notManaged("registration", "passkey"),
	notManaged("registration", "webauthn"),
	// Kratos 설정에 이 method의 훅 목록이 없다
	notManaged("registration", "profile"),
	notManaged("registration", "saml"),
	// method별 목록이 비었을 때 대신 쓰는 목록
	managed("registration", FlowWide, nil),

	// 게스트의 프로필 변경을 애플리케이션에 알린다
	managed("settings", "profile", guestSettings("profile")),
	// 게스트의 비밀번호 변경을 애플리케이션에 알리고 다른 세션을 만료한다
	managed("settings", "password", guestSettings("password"), credentialChangeRevokesSessions),
	// 게스트의 소셜 로그인 연결 변경을 애플리케이션에 알린다
	managed("settings", "oidc", guestSettings("oidc")),
	// 그 밖의 설정 method는 config가 정하지 않는다
	notManaged("settings", "lookup_secret"),
	notManaged("settings", "passkey"),
	notManaged("settings", "totp"),
	notManaged("settings", "webauthn"),
	// Kratos 설정에 이 method의 훅 목록이 없다
	notManaged("settings", "saml"),
	// method별 목록이 비었을 때 대신 쓰는 목록
	managed("settings", FlowWide, nil),

	// 계정을 복구하면 다른 세션을 모두 만료한다
	managed("recovery", FlowWide, nil, credentialChangeRevokesSessions),
	// 이메일 인증 뒤에는 Kratos의 기본 동작만 적용한다
	managed("verification", FlowWide, nil),
}

// managed는 web hook(nil이면 없음) 다음에 rules의 훅을 차례로 두는 시점이다.
func managed(flow, method string, web *WebHook, rules ...[]string) HookPoint {
	return HookPoint{Flow: flow, Method: method, Managed: true, WebHook: web, Hooks: slices.Concat(rules...)}
}

// notManaged는 config가 훅 목록을 정하지 않는 시점이다.
func notManaged(flow, method string) HookPoint {
	return HookPoint{Flow: flow, Method: method}
}

// HookPoint는 훅을 실행하는 시점 하나와 그 시점에 대한 config의 결정이다.
type HookPoint struct {
	// Flow는 Kratos 플로우 이름이다
	Flow string
	// Method는 제출 method 이름이다. FlowWide면 플로우의 after.hooks다
	Method string
	// Managed가 false면 config가 이 시점의 훅 목록을 정하지 않는다
	Managed bool
	// WebHook은 훅 주소가 있을 때 목록 맨 앞에 두는 web hook이다. nil이면 두지 않는다
	WebHook *WebHook
	// Hooks는 web hook 다음에 차례로 두는 Kratos 훅 이름이다
	Hooks []string
}

// Key는 이 시점의 훅 목록을 두는 Kratos 설정 키(점으로 구분)다.
func (p HookPoint) Key() string {
	if p.Method == FlowWide {
		return "selfservice.flows." + p.Flow + ".after.hooks"
	}
	return "selfservice.flows." + p.Flow + ".after." + p.Method + ".hooks"
}

// Undecided는 flows(플로우 → method)의 method 가운데 points에 행이 없는 것과, points의 method 행 가운데 flows에 없는 것을
// 한 줄씩 적은 목록이다. flows에 없는 플로우의 행은 보지 않는다.
func Undecided(points []HookPoint, flows map[string][]string) []string {
	rows := map[[2]string]bool{}
	for _, p := range points {
		rows[[2]string{p.Flow, p.Method}] = true
	}
	var out []string
	for _, flow := range slices.Sorted(maps.Keys(flows)) {
		for _, method := range slices.Sorted(slices.Values(flows[flow])) {
			if !rows[[2]string{flow, method}] {
				out = append(out, fmt.Sprintf("%s 플로우의 method %s에 대한 결정이 HookPoints에 없음", flow, method))
			}
		}
	}
	for _, p := range points {
		methods, ok := flows[p.Flow]
		if ok && p.Method != FlowWide && !slices.Contains(methods, p.Method) {
			out = append(out, fmt.Sprintf("HookPoints의 %s 플로우 method %s는 제출 경로가 받지 않음", p.Flow, p.Method))
		}
	}
	return out
}

// 훅 요청 본문(Jsonnet). schema가 %s인 identity가 아니면 호출하지 않는다('cancel').
const (
	loginBody = `function(ctx) if ctx.identity.schema_id != %s then error 'cancel' else {
  identity_id: ctx.identity.id,
  schema_id: ctx.identity.schema_id,
}
`
	settingsBody = `function(ctx) if ctx.identity.schema_id != %s then error 'cancel' else {
  identity_id: ctx.identity.id,
  schema_id: ctx.identity.schema_id,
  traits: ctx.identity.traits,
}
`
)

// Kratos 설정의 훅 이름과 주소 키.
const (
	hookKey = "hook"
	urlKey  = "url"
)

// HookListenerURL은 Kratos가 web hook을 보내는 Envoy 훅 리스너의 주소다.
var HookListenerURL = "http://" +
	net.JoinHostPort(layout.KratosHookListenHost, strconv.Itoa(layout.KratosHookListenPort))

// WebHookPaths는 HookPoints의 WebHook 경로다. 같은 경로는 한 번만 적는다.
func WebHookPaths() []string {
	var paths []string
	for _, p := range HookPoints {
		if p.WebHook != nil && !slices.Contains(paths, p.WebHook.Path) {
			paths = append(paths, p.WebHook.Path)
		}
	}
	return paths
}

// hookLists는 HookPoints 가운데 관리하는 시점마다 h로 만든 훅 목록이다. 키는 HookPoint.Key다. h.Enabled가 true이면 WebHook이
// 있는 시점의 목록 맨 앞에 web hook을 둔다.
func hookLists(h Hooks) (map[string][]map[string]any, error) {
	schema, err := json.Marshal(h.SchemaID)
	if err != nil {
		return nil, err
	}
	lists := map[string][]map[string]any{}
	for _, p := range HookPoints {
		if !p.Managed {
			continue
		}
		list := []map[string]any{}
		if p.WebHook != nil && h.Enabled {
			list = append(list, webHook(p.WebHook.Path, fmt.Sprintf(p.WebHook.Body, schema)))
		}
		for _, name := range p.Hooks {
			list = append(list, map[string]any{hookKey: name})
		}
		lists[p.Key()] = list
	}
	return lists, nil
}

// webHook은 body(Jsonnet)를 HookListenerURL+path로 POST하는 web hook이다. Authorization 헤더는 Envoy 훅 리스너가 넣는다.
func webHook(path, body string) map[string]any {
	return map[string]any{hookKey: "web_hook", "config": map[string]any{
		urlKey:   HookListenerURL + path,
		"method": "POST",
		"body":   "base64://" + base64.StdEncoding.EncodeToString([]byte(body)),
		// 애플리케이션의 거부 응답(messages)을 플로우의 오류로 반환한다
		"response": map[string]any{"parse": true},
	}}
}
