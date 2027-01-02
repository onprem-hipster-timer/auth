package routing

import (
	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"net"
	"strconv"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/docformat"
	"github.com/onprem-hipster-timer/auth/internal/adapter/mailhook"
	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/extproc/hooktoken"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
)

// unavailable은 리스너가 외부 주소에 연결하지 못하거나 시간 안에 응답을 받지 못했을 때의 응답이다.
const unavailable = "503 또는 504"

// Envoy는 Envoy의 시간·본문 상한 표다.
func Envoy() [][]string {
	ready := code(envvar.HealthReadyTimeout.Name) + "(기본 " + seconds(layout.DefaultReadyTimeout) + ")"
	return [][]string{
		{"구간", "제한", "초과 시 응답"},
		{"요청 수신 시작부터 Kratos, Hydra로 전달 완료까지(policy 서비스 대기 시간 포함)", seconds(layout.RequestTimeout), "408"},
		{"policy 서비스의 메시지당 응답 시간", seconds(layout.MessageTimeout), "504(요청을 전달하지 않음)"},
		{"Kratos 연결 시간", seconds(layout.KratosConnectTimeout), "503"},
		{"Kratos 응답 시간", seconds(layout.KratosResponseTimeout), "504"},
		{"요청 본문 크기(클라이언트 정보 리스너와 DNS over HTTPS 리스너를 뺀 모든 리스너의 모든 경로)",
			count(layout.MaxRequestBytes) + "바이트", "413(요청을 전달하지 않음)"},
		{"훅 리스너의 애플리케이션 연결 시간", seconds(layout.KratosHookConnectTimeout), "503"},
		{"훅 리스너의 애플리케이션 응답 시간", seconds(layout.KratosHookResponseTimeout), "504"},
		{"hook-client의 응답 시간", seconds(layout.HookTokenMessageTimeout), "504(요청을 전달하지 않음)"},
		{"클라이언트 정보 리스너의 문서 응답 시간(프록시 연결과 TLS 연결 포함)", seconds(layout.ClientDocumentTimeout), unavailable},
		{"클라이언트 정보 리스너의 " + code("jwks_uri") + " 응답 시간(프록시 연결과 TLS 연결 포함)", seconds(layout.ClientKeysTimeout), unavailable},
		{"클라이언트 정보 리스너의 " + code("jwks_uri") + " 응답 본문 크기", count(layout.ClientKeysMaxBytes) + "바이트", "500"},
		{"DNS over HTTPS 리스너의 resolver 이름 풀이, 연결, 응답 시간 각각", seconds(layout.DoHTimeout), unavailable},
		{"DNS over HTTPS 리스너의 응답 본문 크기", count(layout.DoHMaxResponseBytes) + "바이트", "500"},
		{code(layout.ReadyPath) + " 요청에서 Kratos의 응답 시간", ready, "503(Hydra로 전달하지 않음)"},
		{code(layout.ReadyPath) + " 요청에서 Hydra의 응답 시간", ready, "504"},
	}
}

// HookToken은 hook-client가 Hydra에서 훅 요청 토큰을 받는 방법 표다.
func HookToken() [][]string {
	hydra := hooktoken.LocalHydra()
	admin := hydra.Admin + "/admin/clients"
	return [][]string{
		{"항목", "값"},
		{"토큰 요청", code("POST "+hydra.Public+layout.HydraTokenPath) + "(" + code("grant_type=client_credentials") + ", " +
			code("client_id") + ", " + code("client_secret") + ", " + code("audience") + " 폼)"},
		{"토큰을 요청하는 시점", "훅 요청이 왔는데 받아 둔 토큰이 없거나 갱신 시점이 지났을 때. 동시에 온 훅 요청은 토큰 요청 하나를 기다림"},
		{"갱신 시점", "토큰을 요청한 때부터 " + code("expires_in") + "에서 " + seconds(layout.HookTokenRenewBefore) +
			"를 뺀 시간이 지났을 때. " + seconds(layout.HookTokenRenewBefore) + "가 유효 시간의 절반보다 길면 절반이 지났을 때"},
		{"훅 클라이언트 등록", code("DELETE "+admin+"/<client_id>") + " 뒤 " + code("POST "+admin) + ". 첫 토큰 요청 전에 한 번, " +
			"토큰 요청에 Hydra가 " + code("invalid_client") + "로 응답했을 때 한 번 더 등록하고 토큰을 다시 요청함"},
		{"훅 요청 하나의 토큰을 기다리는 시간", seconds(layout.HookTokenTimeout) + "(앞선 요청이 받는 토큰을 기다리는 시간과 등록 포함)"},
		{"토큰을 받지 못했을 때", "훅 요청을 애플리케이션에 전달하지 않고 401로 응답. 다음 훅 요청이 토큰을 다시 요청함"},
		{"hook-client에 연결하지 못했을 때", "훅 요청을 애플리케이션에 전달하지 않고 500으로 응답"},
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
		{docformat.HookClientName + whenSet(envvar.KratosHookURL),
			"gRPC 상태 확인(" + code("grpc.health.v1.Health/Check") + ", 전체 서비스). Hydra를 호출하지 않음",
			interval, timeout, failures, healthy},
		{"Smokescreen" + whenSet(envvar.ClientIDMetadataEnabled), "TCP 연결. 아무것도 보내지 않음",
			interval, timeout, failures, healthy},
	}
	for _, name := range []string{docformat.ConsentName, "Kratos", "Hydra"} {
		rows = append(rows, []string{name, code("GET " + layout.AlivePath), interval, timeout,
			failures + ", 또는 200이 아닌 응답 1회", healthy})
	}
	return rows
}

// whenSet은 v를 설정했을 때만 해당한다고 덧붙이는 말이다.
func whenSet(v envvar.Var) string {
	return "(" + code(v.Name) + " 설정 시)"
}

// Outbound는 policy 서비스와 인가 서비스가 외부를 호출하는 표다.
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
			"메일 발송이 필요한 POST 요청에 Kratos가 200 또는 303으로 응답했을 때" + whenSet(envvar.MailSubmitHookURL),
			seconds(mailhook.Timeout), "로그를 남기고 응답은 그대로 전달"},
		{code("GET <client_id>") + "(Client ID Metadata Document, " + docformat.EnvoyName + " 클라이언트 정보 리스너와 " +
			code(envvar.ClientIDMetadataProxy.Name) + "의 프록시를 거침)",
			code("client_id") + "가 " + code("https://") + " 주소인 인가 요청이나 토큰 요청 중 기억한 문서가 없을 때" +
				whenSet(envvar.ClientIDMetadataEnabled),
			"연결 " + seconds(clientid.ConnectTimeout) + ", 전체 " + seconds(clientid.FetchTimeout),
			"인가 요청은 전달하지 않고 503 또는 400 " + code("invalid_client") + "로 응답. 토큰 요청은 정한 기간까지 등록된 값으로 전달"},
		{code("POST <"+envvar.ClientIDMetadataResolver.Name+">") + "(DNS over HTTPS, Smokescreen의 A와 AAAA 질의, " +
			docformat.EnvoyName + " DNS over HTTPS 리스너를 거침)",
			"Smokescreen이 " + code("client_id") + "나 " + code("jwks_uri") + "의 호스트에 연결할 때" +
				whenSet(envvar.ClientIDMetadataResolver),
			"질의 하나마다 " + seconds(layout.DoHTimeout),
			"Smokescreen에 SERVFAIL로 답하고, Smokescreen은 연결하지 않음"},
		{code("POST <"+envvar.ClientIDMetadataNewDomainResolver.Name+">") + "(DNS over HTTPS, " +
			code("client_id") + " 호스트의 A와 AAAA 질의, " + docformat.EnvoyName + " DNS over HTTPS 리스너를 거침)",
			"문서를 새로 받았을 때" + whenSet(envvar.ClientIDMetadataNewDomainResolver),
			"두 질의를 합해 " + seconds(layout.DoHTimeout), "최근 등록한 도메인인지 확인하지 못한 것으로 두고 인가 요청을 계속 처리함"},
		{"Hydra의 " + code("GET <jwks_uri>") + "(" + docformat.EnvoyName + " 클라이언트 정보 리스너와 " +
			code(envvar.ClientIDMetadataProxy.Name) + "의 프록시를 거침)",
			code("private_key_jwt") + "를 쓰는 URL " + code("client_id") + " 클라이언트의 토큰 요청에서 Hydra가 기억한 키가 없거나 맞는 키가 없을 때" +
				whenSet(envvar.ClientIDMetadataEnabled),
			"연결을 포함한 요청 하나 " + seconds(layout.ClientKeysTimeout),
			"토큰 요청에 500 " + code("server_error") + "로 응답(응답을 받지 못했거나 429이거나 501이 아닌 5xx이면 Hydra가 두 번까지 더 요청한 뒤)"},
		{code(upstreams.HydraAdmin+"/admin/clients") + "(조회, 생성, 수정, 삭제)",
			"문서를 새로 받으려 할 때. 문서를 확인하지 못하는 클라이언트는 지움" + whenSet(envvar.ClientIDMetadataEnabled),
			"연결 " + seconds(oauthflow.HydraConnectTimeout) + ", 응답 " + seconds(oauthflow.HydraResponseTimeout),
			"인가 요청은 전달하지 않고 503 또는 400 " + code("invalid_client") + "로 응답. 토큰 요청은 503 " +
				code("temporarily_unavailable") + "로 응답"},
	}
}
