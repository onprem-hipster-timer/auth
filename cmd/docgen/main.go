// docgen은 문서 사이트가 싣는 값 표를 코드의 상수와 구조에서 만들어 인자로 받은 디렉터리에 쓴다.
//
//	go run ./cmd/docgen docs/_generated
package main

import (
	"encoding/json/v2"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const header = "<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->\n\n"

func main() {
	if len(os.Args) != 2 {
		log.Fatal("사용법: docgen <출력 디렉터리>")
	}
	for name, content := range render() {
		if err := os.WriteFile(filepath.Join(os.Args[1], name), content, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// render는 파일 이름마다 그 내용이다
func render() map[string][]byte {
	files := map[string][][]string{
		"ports.md":        ports(),
		"headers.md":      headers(),
		"paths.md":        paths(),
		"submit-paths.md": submitPaths(),
		"env.md":          env(),
		"envoy.md":        envoy(),
		"outbound.md":     outbound(),
		"rate-limits.md":  rateLimits(),
		"turnstile.md":    turnstile(),
		"checks.md":       checks(),
		"responses.md":    responses(),
	}
	out := map[string][]byte{}
	for name, rows := range files {
		out[name] = []byte(header + table(rows))
	}
	return out
}

// table은 첫 행을 머리로 둔 Markdown 표다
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
		{"프로세스", "받는 주소", "받는 요청"},
		{"Envoy", address(layout.ListenHost, layout.ListenPort), "클라이언트의 HTTP 요청 전부"},
		{"policy 서비스", address(layout.PolicyHost, layout.PolicyPort), "Envoy의 ext_proc gRPC(HTTP/2)"},
		{"Kratos 공개 API", address(layout.KratosHost, layout.KratosPort),
			code(layout.IdentityPrefix) + "로 시작하는 요청(접두사를 뗀 경로), policy 서비스의 " + code(kratos+"/sessions/whoami")},
		{"Hydra 공개 API", address(layout.HydraHost, layout.HydraPort), "그 밖의 요청(경로 그대로)"},
	}
}

func paths() [][]string {
	rows := [][]string{{"클라이언트가 보낸 경로", "가는 곳", "받는 경로"}}
	for _, path := range []string{
		"/identity/self-service/login/api",
		"/identity/self-service/login?flow=f",
		"/identity/sessions/whoami",
		"/identity/",
		"/identity",
		"/Identity/x",
		"/oauth2/token",
		"/.well-known/openid-configuration",
		"/health/ready",
	} {
		if kratos, ok := layout.KratosPath(path); ok {
			rows = append(rows, []string{code(path), "Kratos", code(kratos)})
		} else {
			rows = append(rows, []string{code(path), "Hydra", code(path)})
		}
	}
	return rows
}

func headers() [][]string {
	var names []string
	for name := range policy.ForwardedHeaders {
		names = append(names, name)
	}
	slices.Sort(names)
	rows := [][]string{{"Kratos로 넘기는 요청 헤더"}}
	for _, name := range names {
		cell := code(name)
		if name == "authorization" {
			cell += "(GET 밖의 설정 제출에서는 지운다)"
		}
		rows = append(rows, []string{cell})
	}
	return append(rows, []string{code(policy.KratosForwardHeadersEnv.Name) + "에 둔 헤더"})
}

func submitPaths() [][]string {
	return [][]string{
		{"제출", "Kratos 쪽 경로"},
		{"로그인", code(layout.LoginSubmitPath)},
		{"가입", code(layout.RegistrationSubmitPath)},
		{"인증", code(layout.VerificationSubmitPath)},
		{"복구", code(layout.RecoverySubmitPath)},
		{"설정", code(layout.SettingsSubmitPath)},
	}
}

func env() [][]string {
	rows := [][]string{{"이름", "기본값", "효과"}}
	for _, v := range policy.EnvVars {
		def := "없음"
		if v.Default != "" {
			def = code(v.Default)
		}
		rows = append(rows, []string{code(v.Name), def, v.Effect})
	}
	return rows
}

func envoy() [][]string {
	return [][]string{
		{"구간", "상한", "넘으면"},
		{"요청을 받기 시작해 Kratos·Hydra로 다 넘길 때까지(policy 서비스를 기다리는 시간 포함)", seconds(layout.RequestTimeout), "Envoy가 408로 답한다"},
		{"policy 서비스가 메시지 하나에 답하기까지", seconds(layout.MessageTimeout), "요청을 넘기지 않고 Envoy가 504로 답한다"},
		{"Kratos에 연결하기까지", seconds(layout.KratosConnectTimeout), "Envoy가 503으로 답한다"},
		{"Kratos가 응답하기까지", seconds(layout.KratosResponseTimeout), "Envoy가 504로 답한다"},
		{"Kratos로 가는 요청 본문", count(layout.KratosMaxRequestBytes) + "바이트", "Kratos에 넘기지 않고 Envoy가 413으로 답한다"},
	}
}

func outbound() [][]string {
	kratos := "http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))
	return [][]string{
		{"요청", "보내는 때", "시간 상한", "닿지 않거나 늦으면"},
		{code("GET "+kratos+"/sessions/whoami") + "(X-Session-Token)", "GET 밖의 설정 제출",
			"연결 " + seconds(policy.WhoamiConnectTimeout) + ", 응답 " + seconds(policy.WhoamiTimeout), "제출을 넘기지 않는다"},
		{code("POST <"+policy.TurnstileVerifyURLEnv.Name+">") + "(secret, response 폼)", "게스트 제출",
			"연결 " + seconds(policy.TurnstileConnectTimeout) + ", 응답 " + seconds(policy.TurnstileTimeout), "제출을 넘기지 않는다"},
		{code("POST <"+policy.MailSubmitHookURLEnv.Name+">") + "(본문 `{}`, " + code(policy.MailSubmitHookHeaderEnv.Name) + "의 헤더)",
			"메일을 큐에 넣는 POST에 Kratos가 200이나 303으로 답했을 때(" + code(policy.MailSubmitHookURLEnv.Name) + "가 있을 때만)",
			seconds(policy.MailSubmitHookTimeout), "로그를 남기고 응답은 그대로 내보낸다"},
	}
}

func rateLimits() [][]string {
	window := seconds(policy.SubmitWindow)
	return [][]string{
		{"세는 단위", "한도"},
		{"메서드, 클라이언트 IP", window + "에 " + strconv.Itoa(policy.SubmitLimit) + "번"},
		{"메서드, 클라이언트 IP, 제출 경로, 식별자", window + "에 " + strconv.Itoa(policy.IdentifierSubmitLimit) + "번"},
		{"메서드, 설정 제출 세션의 identity(없으면 클라이언트 IP)", window + "에 " + strconv.Itoa(policy.SettingsSubmitLimit) + "번"},
	}
}

func turnstile() [][]string {
	return [][]string{
		{"항목", "값"},
		{"X-Turnstile-Token 길이 상한", count(policy.TurnstileTokenMaxLength) + "바이트"},
		{"받은 토큰을 다시 받지 않는 시간", seconds(policy.SpentTokenTTL)},
		{"기억하는 토큰 수 상한(넘치면 오래된 것부터 지운다)", count(policy.SpentTokenMax) + "개"},
	}
}

// status는 응답의 상태 코드와, 본문에 error.id가 있으면 그 값이다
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
	rows := [][]string{{"순서", "단계", "보는 요청과 하는 일", "거절 응답", "켜고 끄는 환경 변수"}}
	for i, step := range policy.CheckSteps {
		var refusals []string
		for _, r := range step.Responses {
			refusals = append(refusals, status(r))
		}
		setting := "없음(늘 본다)"
		if step.Setting != nil {
			setting = code(step.Setting.Name)
		}
		rows = append(rows, []string{strconv.Itoa(i + 1), step.Name, step.Requests, strings.Join(refusals, ", "), setting})
	}
	return rows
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
