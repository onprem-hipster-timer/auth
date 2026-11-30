// docgen은 문서 사이트가 싣는 값 표를 코드의 상수와 구조, deploy/의 파일에서 만들어 인자로 받은 디렉터리에 쓴다.
// deploy/의 파일은 현재 디렉터리를 저장소 루트로 보고 읽으므로 저장소 루트에서 실행한다.
//
//	go run ./cmd/docgen docs/_generated
package main

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/adapter/mailhook"
	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// 표에 적는 프로세스 이름.
const (
	envoyName   = "Envoy"
	policyName  = "policy 서비스"
	consentName = "승인 서비스"
)

const header = "<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->\n\n"

func main() {
	if len(os.Args) != 2 {
		log.Fatal("사용법: docgen <출력 디렉터리>")
	}
	files, err := render(os.DirFS("."))
	if err != nil {
		log.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(os.Args[1], name), content, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// render는 파일 이름마다 그 내용이다. root는 저장소 루트다.
func render(root fs.FS) (map[string][]byte, error) {
	dotenvRows, err := dotenv(root)
	if err != nil {
		return nil, err
	}
	files := map[string][][]string{
		"dotenv.md":       dotenvRows,
		"ports.md":        ports(),
		"headers.md":      headers(),
		"paths.md":        paths(),
		"submit-paths.md": submitPaths(),
		"env.md":          env(),
		"envoy.md":        envoy(),
		"health.md":       health(),
		"outbound.md":     outbound(),
		"rate-limits.md":  rateLimits(),
		"turnstile.md":    turnstileValues(),
		"checks.md":       checks(),
		"admin.md":        admin(),
		"responses.md":    responses(),
	}
	out := map[string][]byte{}
	for name, rows := range files {
		out[name] = []byte(header + table(rows))
	}
	extra, err := kratosExtra()
	if err != nil {
		return nil, err
	}
	out["kratos-extra.md"] = []byte(header + extra)
	out["checks-flow.md"] = []byte(header + checksFlow(policy.CheckSteps))
	out["submit-fields.md"] = []byte(header + submitFields())
	return out, nil
}

// table은 첫 행을 머리로 둔 Markdown 표다.
func table(rows [][]string) string {
	var b strings.Builder
	for i, row := range rows {
		b.WriteString("| " + strings.Join(row, " | ") + " |\n")
		if i == 0 {
			b.WriteString(strings.Repeat("| --- ", len(row)) + "|\n")
		}
	}
	return b.String()
}

func code(s string) string {
	return "`" + s + "`"
}

func address(host string, port uint32) string {
	return code(net.JoinHostPort(host, strconv.Itoa(int(port))))
}

func seconds(d time.Duration) string {
	if d%time.Second != 0 {
		return d.String()
	}
	return strconv.Itoa(int(d/time.Second)) + "초"
}

func count(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func ports() [][]string {
	kratos := "http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))
	return [][]string{
		{"프로세스", "수신 주소", "수신하는 요청"},
		{envoyName, address(layout.ListenHost, layout.ListenPort), "클라이언트의 모든 HTTP 요청"},
		{policyName, address(layout.PolicyHost, layout.PolicyPort), "Envoy의 ext_proc gRPC(HTTP/2)"},
		{"Kratos 공개 API", address(layout.KratosHost, layout.KratosPort),
			code(layout.IdentityPrefix) + "로 시작하는 요청(접두사 제거), policy 서비스의 " + code(kratos+"/sessions/whoami")},
		{consentName, address(layout.ConsentHost, layout.ConsentPort),
			code(layout.ConsentPath) + " 요청과 " + code(layout.ConsentPath+"/") + "로 시작하는 요청(경로 유지), Hydra의 " +
				code("POST "+layout.RefreshHookPath) + "(리프레시 토큰 갱신)"},
		{"Hydra 공개 API", address(layout.HydraHost, layout.HydraPort), "나머지 요청(경로 유지)"},
	}
}

func paths() [][]string {
	rows := [][]string{{"요청 경로", "전달 대상", "전달되는 경로"}}
	for _, path := range []string{
		"/identity/self-service/login/api",
		"/identity/self-service/login?flow=f",
		"/identity/sessions/whoami",
		"/identity/",
		"/identity",
		"/Identity/x",
		"/consent?consent_challenge=c",
		"/consent/request?consent_challenge=c",
		"/consents",
		layout.RefreshHookPath,
		"/oauth2/token",
		"/.well-known/openid-configuration",
		"/health/ready",
		layout.HealthPath,
	} {
		if path == layout.HealthPath {
			rows = append(rows, []string{code(path), "없음(Envoy가 직접 응답)", "없음"})
		} else if kratos, ok := layout.KratosPath(path); ok {
			rows = append(rows, []string{code(path), "Kratos", code(kratos)})
		} else if layout.ToConsent(path) {
			rows = append(rows, []string{code(path), consentName, code(path)})
		} else {
			rows = append(rows, []string{code(path), "Hydra", code(path)})
		}
	}
	return rows
}

func headers() [][]string {
	rows := [][]string{{"Kratos로 전달하지 않는 요청 헤더", "제거하는 곳", "대상 요청"}}
	for _, name := range layout.KratosRemovedHeaders {
		rows = append(rows, []string{code(name), envoyName, code(layout.IdentityPrefix) + "로 시작하는 모든 요청"})
	}
	for _, name := range layout.SettingsSubmitRemovedHeaders {
		rows = append(rows, []string{code(name), envoyName, "설정 변경의 GET 이외 요청"})
	}
	for _, name := range layout.ClientAddressHeaders {
		rows = append(rows, []string{code(name), envoyName,
			code(layout.IdentityPrefix) + "로 시작하는 모든 요청(" + code(envvar.KratosForwardHeaders.Name) + "에 지정한 헤더 제외)"})
	}
	return rows
}

func submitPaths() [][]string {
	return [][]string{
		{"플로우", "Kratos 경로"},
		{"로그인", code(layout.LoginSubmitPath)},
		{"회원 가입", code(layout.RegistrationSubmitPath)},
		{"이메일 인증", code(layout.VerificationSubmitPath)},
		{"계정 복구", code(layout.RecoverySubmitPath)},
		{"설정 변경", code(layout.SettingsSubmitPath)},
	}
}

// submitFlows는 제출 경로와 문서의 플로우 이름, submit-fields.md의 구역 표시 이름이다.
var submitFlows = []struct{ path, name, marker string }{
	{layout.LoginSubmitPath, "로그인", "login"},
	{layout.RegistrationSubmitPath, "회원 가입", "registration"},
	{layout.SettingsSubmitPath, "설정 변경", "settings"},
	{layout.VerificationSubmitPath, "이메일 인증", "verification"},
	{layout.RecoverySubmitPath, "계정 복구", "recovery"},
}

// submitFields는 플로우마다 method와 그 method가 받는 최상위 필드(policy.SubmitMethods)의 표다. 표마다
// <!-- submit-fields:<구역>:start -->와 end 표시로 감싸 따로 포함할 수 있다. 문자열이 아닌 필드는 형식을 붙인다.
func submitFields() string {
	var b strings.Builder
	for i, flow := range submitFlows {
		if i > 0 {
			b.WriteString("\n")
		}
		rows := [][]string{{"method", "필드"}}
		for _, m := range policy.SubmitMethods(flow.path) {
			fields := make([]string, 0, len(m.Fields))
			for _, f := range m.Fields {
				field := code(f.Name)
				if f.Kind != "문자열" {
					field += "(" + f.Kind + ")"
				}
				fields = append(fields, field)
			}
			rows = append(rows, []string{code(m.Method), strings.Join(fields, ", ")})
		}
		b.WriteString("<!-- " + flow.name + " " + flow.path + " -->\n")
		b.WriteString("<!-- submit-fields:" + flow.marker + ":start -->\n\n")
		b.WriteString(table(rows))
		b.WriteString("\n<!-- submit-fields:" + flow.marker + ":end -->\n")
	}
	return b.String()
}

func env() [][]string {
	rows := [][]string{{"이름", "읽는 곳", "기본값", "설명"}}
	for _, list := range []struct {
		reader string
		vars   []envvar.Var
	}{
		{policyName, envvar.Policy}, {"config(Envoy 설정 생성)", envvar.Config}, {consentName, envvar.Consent},
	} {
		for _, v := range list.vars {
			def := "없음"
			if v.Default != "" {
				def = code(v.Default)
			}
			rows = append(rows, []string{code(v.Name), list.reader, def, v.Effect})
		}
	}
	return rows
}

// composeRef는 Compose 파일의 변수 참조(${NAME, ${NAME:-, ${NAME:? 등)다.
var composeRef = regexp.MustCompile(`\$\{(\w+)(:\?)?`)

// dotenv는 deploy/env.example의 변수 표다. 설명은 변수 바로 위의 주석 줄, 기본값은 env.example의 값이고,
// deploy/compose.yaml이 ${NAME:?로 참조하는 변수를 필수로 표시한다.
// 설명 주석이 없는 변수, Compose 파일이 참조하지 않는 변수, Compose 파일이 참조하지만 env.example에 없는 변수가 있으면 오류를 반환한다.
func dotenv(root fs.FS) ([][]string, error) {
	example, err := fs.ReadFile(root, "deploy/env.example")
	if err != nil {
		return nil, err
	}
	compose, err := fs.ReadFile(root, "deploy/compose.yaml")
	if err != nil {
		return nil, err
	}
	required := map[string]bool{}
	for _, m := range composeRef.FindAllStringSubmatch(string(compose), -1) {
		required[m[1]] = required[m[1]] || m[2] != ""
	}
	rows := [][]string{{"변수", "필수", "기본값", "설명"}}
	listed := map[string]bool{}
	comment := ""
	for line := range strings.Lines(string(example)) {
		line = strings.TrimRight(line, "\r\n")
		if text, ok := strings.CutPrefix(line, "#"); ok {
			comment = strings.TrimSpace(text)
			continue
		}
		if line == "" {
			comment = ""
			continue
		}
		name, row, err := dotenvRow(line, comment, required)
		if err != nil {
			return nil, err
		}
		listed[name] = true
		rows = append(rows, row)
		comment = ""
	}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(required)) {
		if !listed[name] {
			errs = append(errs, fmt.Errorf("deploy/compose.yaml이 참조하는 %s가 deploy/env.example에 없음", name))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return rows, nil
}

// dotenvRow는 env.example의 "NAME=값" 줄과 그 바로 위 주석 comment로 만든 표의 행과 변수 이름이다.
func dotenvRow(line, comment string, required map[string]bool) (string, []string, error) {
	name, value, ok := strings.Cut(line, "=")
	if !ok {
		return "", nil, fmt.Errorf("deploy/env.example의 %q 줄이 NAME=값 꼴이 아님", line)
	}
	if comment == "" {
		return "", nil, fmt.Errorf("deploy/env.example의 %s 바로 위에 설명 주석이 없음", name)
	}
	req, referenced := required[name]
	if !referenced {
		return "", nil, fmt.Errorf("deploy/env.example의 %s를 deploy/compose.yaml이 참조하지 않음", name)
	}
	mark := "아니요"
	if req {
		mark = "예"
	}
	def := "없음"
	if value != "" {
		def = code(value)
	}
	return name, []string{code(name), mark, def, comment}, nil
}

func envoy() [][]string {
	return [][]string{
		{"구간", "제한", "초과 시 응답"},
		{"요청 수신 시작부터 Kratos, Hydra로 전달 완료까지(policy 서비스 대기 시간 포함)", seconds(layout.RequestTimeout), "408"},
		{"policy 서비스의 메시지당 응답 시간", seconds(layout.MessageTimeout), "504(요청을 전달하지 않음)"},
		{"Kratos 연결 시간", seconds(layout.KratosConnectTimeout), "503"},
		{"Kratos 응답 시간", seconds(layout.KratosResponseTimeout), "504"},
		{"Kratos로 가는 요청의 본문 크기", count(layout.KratosMaxRequestBytes) + "바이트", "413(요청을 전달하지 않음)"},
	}
}

func health() [][]string {
	interval, timeout := seconds(layout.HealthCheckInterval), seconds(layout.HealthCheckTimeout)
	failures := "연결 실패 또는 제한 시간 초과 연속 " + strconv.Itoa(layout.HealthCheckUnhealthyAt) + "회"
	healthy := "연속 " + strconv.Itoa(layout.HealthCheckHealthyAt) + "회 성공"
	rows := [][]string{
		{"검사 대상", "검사 요청", "간격", "응답 제한 시간", "비정상 판정", "정상 판정"},
		{policyName, "gRPC 상태 확인(" + code("grpc.health.v1.Health/Check") + ", 전체 서비스)",
			interval, timeout, failures, healthy},
	}
	for _, name := range []string{consentName, "Kratos", "Hydra"} {
		rows = append(rows, []string{name, code("GET " + layout.UpstreamHealthPath), interval, timeout,
			failures + ", 또는 200이 아닌 응답 1회", healthy})
	}
	return rows
}

func outbound() [][]string {
	kratos := "http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))
	whoamiCall := code("GET " + kratos + "/sessions/whoami")
	upstreams := consent.LocalUpstreams()
	whoamiLimit := "연결 " + seconds(whoami.ConnectTimeout) + ", 응답 " + seconds(whoami.Timeout)
	return [][]string{
		{"호출", "호출 시점", "제한 시간", "실패 시 처리"},
		{whoamiCall + "(X-Session-Token, Cookie)", "설정 변경의 GET 이외 요청", whoamiLimit, "요청을 전달하지 않음"},
		{whoamiCall + "(Kratos 응답의 Set-Cookie로 만든 Cookie)",
			"로그인, 회원 가입 POST 요청에 Kratos가 Set-Cookie와 함께 422(" + code("browser_location_change_required") + ")로 응답했을 때",
			whoamiLimit, "로그를 남기고 접근 기록 없이 응답을 그대로 전달"},
		{consentName + "의 " + code(upstreams.HydraAdmin+"/admin/oauth2/auth/requests/consent") + "(조회, 수락, 거부), " +
			code("GET "+upstreams.KratosAdmin+"/admin/identities/<subject>") + ", " + whoamiCall + "(X-Session-Token, Cookie)",
			code(layout.ConsentPath) + " 요청",
			"연결 " + seconds(consent.ConnectTimeout) + ", 요청 하나의 호출 전체 " + seconds(consent.RequestTimeout), "502로 응답"},
		{consentName + "의 " + code("GET "+upstreams.KratosAdmin+"/admin/identities/<subject>"),
			"Hydra의 리프레시 토큰 갱신(" + code("POST "+layout.RefreshHookPath) + ")",
			"연결을 포함한 호출 전체 " + seconds(consent.RefreshTimeout),
			"502로 응답(Hydra는 두 번 더 요청한 뒤 토큰 요청에 500 " + code("server_error") + "로 응답), identity가 없거나(404) " +
				code("state") + "가 " + code("active") + "가 아니면 403으로 응답(Hydra는 토큰 요청에 403 " + code("access_denied") + "로 응답)"},
		{code("POST <"+envvar.TurnstileVerifyURL.Name+">") + "(secret, response 폼)", "게스트 요청",
			"연결 " + seconds(turnstile.ConnectTimeout) + ", 응답 " + seconds(turnstile.Timeout), "요청을 전달하지 않음"},
		{code("POST <"+envvar.MailSubmitHookURL.Name+">") +
			"(본문 `{}`, " + code(envvar.MailSubmitHookHeader.Name) + " 헤더 포함)",
			"메일 발송이 필요한 POST 요청에 Kratos가 200 또는 303으로 응답했을 때(" + code(envvar.MailSubmitHookURL.Name) + " 설정 시)",
			seconds(mailhook.Timeout), "로그를 남기고 응답은 그대로 전달"},
	}
}

func admin() [][]string {
	rows := [][]string{{"메서드", "요청 경로", "Kratos 관리 API 경로", "쿼리 문자열", "요청"}}
	for _, op := range layout.AdminOperations {
		query := map[bool]string{true: "허용", false: "거부"}[op.Query]
		external := strings.TrimSuffix(layout.IdentityPrefix, "/") + op.Path
		rows = append(rows, []string{op.Method, code(external), code(op.Path), query, op.Description})
	}
	return rows
}

func rateLimits() [][]string {
	l := policy.DefaultLimits
	window := seconds(l.Window)
	setting := func(v envvar.Var) string {
		return code(v.Name) + ", " + code(envvar.RateLimitWindow.Name)
	}
	return [][]string{
		{"집계 단위", "기본 허용 횟수", "환경 변수"},
		{"메서드, 클라이언트 IP", window + "당 " + strconv.Itoa(l.PerIP) + "회", setting(envvar.RateLimitPerIP)},
		{"메서드, 클라이언트 IP, 제출 경로, 식별자", window + "당 " + strconv.Itoa(l.PerIdentifier) + "회",
			setting(envvar.RateLimitPerIdentifier)},
		{"메서드, 설정 변경 세션의 identity(없으면 클라이언트 IP)", window + "당 " + strconv.Itoa(l.PerIdentity) + "회",
			setting(envvar.RateLimitPerIdentity)},
	}
}

func turnstileValues() [][]string {
	return [][]string{
		{"항목", "값"},
		{"X-Turnstile-Token 최대 길이", count(policy.TurnstileTokenMaxLength) + "바이트"},
		{"사용된 토큰의 재사용 차단 시간", seconds(turnstile.SpentTokenTTL)},
		{"저장하는 토큰의 최대 개수(초과 시 오래된 것부터 삭제)", count(turnstile.SpentTokenMax) + "개"},
	}
}

// status는 응답의 상태 코드와, 본문에 error.id가 있으면 그 값이다.
func status(r policy.Response) string {
	var body struct {
		Error struct {
			ID string `json:"id"`
		} `json:"error"`
	}
	s := strconv.Itoa(int(r.Status))
	if json.Unmarshal([]byte(r.Body), &body) == nil && body.Error.ID != "" {
		s += " " + code(body.Error.ID)
	}
	return s
}

func checks() [][]string {
	rows := [][]string{{"순서", "단계", "대상 요청과 처리", "거부 응답", "관련 환경 변수"}}
	for i, step := range policy.CheckSteps {
		var refusals []string
		for _, r := range step.Responses {
			refusals = append(refusals, status(r))
		}
		setting := "없음(항상 적용)"
		if step.Setting != nil {
			setting = code(step.Setting.Name)
		}
		rows = append(rows, []string{strconv.Itoa(i + 1), step.Name, step.Requests, strings.Join(refusals, ", "), setting})
	}
	return rows
}

// checksFlowRow는 순서도의 한 줄에 놓는 단계 수다.
const checksFlowRow = 4

// checksFlow는 steps의 순서를 Mermaid 순서도로 그린 코드 블록이다. 단계를 checksFlowRow개씩 왼쪽에서 오른쪽으로 잇고, 그 줄을
// 위에서 아래로 쌓는다. 줄마다 테두리와 제목이 보이지 않는 subgraph로 두고 subgraph끼리 이어야 Mermaid가 줄 안의 방향을 따른다.
// 단계마다 이름, 거부 응답(한 줄에 하나), 관련 환경 변수를 적는다.
func checksFlow(steps []policy.CheckStep) string {
	lines := []string{"flowchart TB", `start(["Kratos로 가는 요청"])`}
	var stepIDs, rowIDs []string
	for i, step := range steps {
		n := strconv.Itoa(i + 1)
		if i%checksFlowRow == 0 {
			if i > 0 {
				lines = append(lines, "end")
			}
			rowIDs = append(rowIDs, "row"+strconv.Itoa(len(rowIDs)+1))
			lines = append(lines, "subgraph "+rowIDs[len(rowIDs)-1]+` [" "]`, "    direction LR")
		}
		var refusals []string
		for _, r := range step.Responses {
			refusals = append(refusals, strings.ReplaceAll(status(r), "`", ""))
		}
		text := "<b>" + n + ". " + step.Name + "</b><br/>거부 시 " + strings.Join(refusals, "<br/>")
		if step.Setting != nil {
			text += "<br/>" + step.Setting.Name
		}
		lines = append(lines, "    s"+n+`["`+label(text)+`"]`)
		if i%checksFlowRow != 0 {
			lines = append(lines, "    "+stepIDs[i-1]+" --> s"+n)
		}
		stepIDs = append(stepIDs, "s"+n)
	}
	if len(steps) > 0 {
		lines = append(lines, "end")
	}
	lines = append(lines, `done(["Kratos로 전달"])`)
	ids := append(append([]string{"start"}, rowIDs...), "done")
	for i := 1; i < len(ids); i++ {
		lines = append(lines, ids[i-1]+" --> "+ids[i])
	}
	lines = append(lines,
		"classDef step fill:transparent,stroke:#00ADD8,stroke-width:2px",
		"classDef edge fill:transparent,stroke:#607D8B,stroke-width:2px",
		"classDef row fill:transparent,stroke:transparent",
		"class "+strings.Join(stepIDs, ",")+" step",
		"class start,done edge",
		"class "+strings.Join(rowIDs, ",")+" row",
	)
	return "```mermaid\n" + lines[0] + "\n    " + strings.Join(lines[1:], "\n    ") + "\n```\n"
}

// label은 Mermaid의 따옴표 안 글자로 쓸 수 있게 큰따옴표를 바꾼 s다.
func label(s string) string {
	return strings.ReplaceAll(s, `"`, "#quot;")
}

func responses() [][]string {
	rows := [][]string{{"상태", "본문"}}
	seen := map[policy.Response]bool{}
	for _, step := range policy.CheckSteps {
		for _, r := range step.Responses {
			if seen[r] {
				continue
			}
			seen[r] = true
			body := strings.ReplaceAll(r.Body, "%d", "<Retry-After 값>")
			rows = append(rows, []string{strconv.Itoa(int(r.Status)), code(body)})
		}
	}
	return rows
}

// exampleHooks는 예시 Kratos 추가 설정에 쓰는 훅 설정이다.
var exampleHooks = kratosconfig.Hooks{
	URL: "https://app.example.com/kratos-hooks", Authorization: "(KRATOS_HOOK_AUTHORIZATION)", SchemaID: "guest",
}

const base64Prefix = "base64://"

// kratosExtra는 예시 값으로 만든 Kratos 추가 설정(JSON)과, 그 안에 base64로 들어간 Jsonnet을 풀어 쓴 코드 블록을 하나씩 접힌
// 상자에 담은 것이다. JSON의 base64 값은 Jsonnet 상자의 번호로 바꿔 적는다. Jsonnet 상자의 제목에는 그 Jsonnet을 쓰는 첫 키 경로를,
// 본문 첫 줄에는 나머지 키 경로를 적는다.
func kratosExtra() (string, error) {
	out, err := kratosconfig.Render(exampleHooks)
	if err != nil {
		return "", err
	}
	var config any
	if err := json.Unmarshal(out, &config); err != nil {
		return "", err
	}
	var encoded []string
	keys := map[string][]string{}
	walkBase64(config, "", func(key, value string) {
		if _, ok := keys[value]; !ok {
			encoded = append(encoded, value)
		}
		keys[value] = append(keys[value], key)
	})
	text := string(out)
	var b strings.Builder
	for i, value := range encoded {
		n := strconv.Itoa(i + 1)
		text = strings.ReplaceAll(text, `"`+value+`"`, `"`+base64Prefix+"<Jsonnet "+n+`>"`)
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, base64Prefix))
		if err != nil {
			return "", err
		}
		var others []string
		for _, k := range keys[value][1:] {
			others = append(others, code(k))
		}
		b.WriteString("\n" + collapsed("Jsonnet "+n+"("+keys[value][0]+")", others, "jsonnet", string(decoded)))
	}
	return collapsed("Kratos 추가 설정(JSON)", nil, "json", text) + b.String(), nil
}

// collapsed는 title을 제목으로 단 접힌 note 상자에 language 코드 블록 content를 담은 것이다. others가 있으면 코드 블록 앞에
// 이 Jsonnet을 함께 쓰는 위치로 적는다.
func collapsed(title string, others []string, language, content string) string {
	body := ""
	if len(others) > 0 {
		body = "이 Jsonnet을 함께 쓰는 위치 " + strings.Join(others, ", ") + "\n\n"
	}
	body += "```" + language + "\n" + strings.TrimSuffix(content, "\n") + "\n```"
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = "    " + line
		}
	}
	return `??? note "` + strings.ReplaceAll(title, `"`, "&quot;") + "\"\n\n" + strings.Join(lines, "\n") + "\n"
}

// walkBase64는 v 안의 base64Prefix로 시작하는 문자열마다 키 경로와 값으로 f를 부른다. 객체의 키는 정렬한 순서로 돈다.
func walkBase64(v any, key string, f func(key, value string)) {
	switch v := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			next := k
			if key != "" {
				next = key + "." + k
			}
			walkBase64(v[k], next, f)
		}
	case []any:
		for i, item := range v {
			walkBase64(item, key+"["+strconv.Itoa(i)+"]", f)
		}
	case string:
		if strings.HasPrefix(v, base64Prefix) {
			f(key, v)
		}
	}
}
