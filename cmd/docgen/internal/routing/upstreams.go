package routing

import (
	"net"
	"strconv"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/docformat"
	"github.com/onprem-hipster-timer/auth/internal/adapter/mailhook"
	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
)

// Envoy는 Envoy의 시간·본문 상한 표다.
func Envoy() [][]string {
	return [][]string{
		{"구간", "제한", "초과 시 응답"},
		{"요청 수신 시작부터 Kratos, Hydra로 전달 완료까지(policy 서비스 대기 시간 포함)", seconds(layout.RequestTimeout), "408"},
		{"policy 서비스의 메시지당 응답 시간", seconds(layout.MessageTimeout), "504(요청을 전달하지 않음)"},
		{"Kratos 연결 시간", seconds(layout.KratosConnectTimeout), "503"},
		{"Kratos 응답 시간", seconds(layout.KratosResponseTimeout), "504"},
		{"Kratos, Hydra, 승인 서비스로 가는 요청의 본문 크기(" + code(layout.AdminPrefix) + " 하위 요청 제외)",
			count(layout.MaxRequestBytes) + "바이트", "413(요청을 전달하지 않음)"},
	}
}

// Health는 Envoy가 대상을 검사하는 방법 표다.
func Health() [][]string {
	interval, timeout := seconds(layout.HealthCheckInterval), seconds(layout.HealthCheckTimeout)
	failures := "연결 실패 또는 제한 시간 초과 연속 " + strconv.Itoa(layout.HealthCheckUnhealthyAt) + "회"
	healthy := "연속 " + strconv.Itoa(layout.HealthCheckHealthyAt) + "회 성공"
	rows := [][]string{
		{"검사 대상", "검사 요청", "간격", "응답 제한 시간", "비정상 판정", "정상 판정"},
		{docformat.PolicyName, "gRPC 상태 확인(" + code("grpc.health.v1.Health/Check") + ", 전체 서비스)",
			interval, timeout, failures, healthy},
	}
	for _, name := range []string{docformat.ConsentName, "Kratos", "Hydra"} {
		rows = append(rows, []string{name, code("GET " + layout.UpstreamHealthPath), interval, timeout,
			failures + ", 또는 200이 아닌 응답 1회", healthy})
	}
	return rows
}

// Outbound는 policy 서비스와 승인 서비스가 외부를 호출하는 표다.
func Outbound() [][]string {
	kratos := "http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))
	whoamiCall := code("GET " + kratos + "/sessions/whoami")
	upstreams := consent.LocalUpstreams()
	whoamiLimit := "연결 " + seconds(whoami.ConnectTimeout) + ", 응답 " + seconds(whoami.Timeout)
	return [][]string{
		{"호출", "호출 시점", "제한 시간", "실패 시 처리"},
		{whoamiCall + "(X-Session-Token, Cookie)", "설정 변경의 GET 이외 요청", whoamiLimit, "요청을 전달하지 않음"},
		{docformat.ConsentName + "의 " + code(upstreams.HydraAdmin+"/admin/oauth2/auth/requests/consent") + "(조회, 수락, 거부), " +
			code("GET "+upstreams.KratosAdmin+"/admin/identities/<subject>") + ", " + whoamiCall + "(X-Session-Token, Cookie)",
			code(layout.ConsentPath) + " 요청",
			"연결 " + seconds(consent.ConnectTimeout) + ", 요청 하나의 호출 전체 " + seconds(consent.RequestTimeout), "502로 응답"},
		{docformat.ConsentName + "의 " + code("GET "+upstreams.KratosAdmin+"/admin/identities/<subject>"),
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
