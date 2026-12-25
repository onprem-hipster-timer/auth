// Package routing은 Envoy가 받는 주소와 경로, 헤더 처리, 관리 경로, 접근 로그, 상태 검사, 외부 호출의 표를 만든다.
package routing

import (
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/docformat"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// Ports는 프로세스마다 받는 주소 표다.
func Ports() [][]string {
	kratos := "http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))
	return [][]string{
		{"프로세스", "수신 주소", "수신하는 요청"},
		{docformat.EnvoyName, address(layout.ListenHost, layout.ListenPort), "클라이언트의 모든 HTTP 요청"},
		{docformat.PolicyName, address(layout.PolicyHost, layout.PolicyPort), "Envoy의 ext_proc gRPC(HTTP/2)"},
		{"Kratos 공개 API", address(layout.KratosHost, layout.KratosPort),
			code(layout.IdentityPrefix) + "로 시작하는 요청(접두사 제거), Envoy가 확인하는 " + code("GET "+layout.ReadyPath) +
				", policy 서비스의 " + code(kratos+"/sessions/whoami")},
		{docformat.ConsentName, address(layout.ConsentHost, layout.ConsentPort),
			code(layout.ConsentPath) + " 요청과 " + code(layout.ConsentPath+"/") + "로 시작하는 요청(경로 유지), Hydra의 " +
				code("POST "+layout.RefreshHookPath) + "(리프레시 토큰 갱신)"},
		{"Hydra 공개 API", address(layout.HydraHost, layout.HydraPort), "Envoy가 전달하는 Hydra 경로의 요청(경로 유지), hook-client의 토큰 요청"},
		{docformat.EnvoyName + " 훅 리스너", address(layout.KratosHookListenHost, layout.KratosHookListenPort),
			"Kratos의 애플리케이션 훅 요청(" + code(envvar.KratosHookURL.Name) + " 설정 시)"},
		{docformat.HookClientName, address(layout.HookClientHost, layout.HookClientPort),
			"Envoy 훅 리스너의 ext_proc gRPC(HTTP/2, " + code(envvar.KratosHookURL.Name) + " 설정 시)"},
		{docformat.EnvoyName + " 클라이언트 정보 리스너", address(layout.ClientMetadataListenHost, layout.ClientMetadataListenPort),
			"policy 서비스가 Client ID Metadata Document를, Hydra가 클라이언트의 키(" + code("jwks_uri") + ")를 가져오는 " +
				code("GET /<호스트>[:포트]/<경로>") + "(" +
				code(envvar.ClientIDMetadataEnabled.Name) + " 설정 시)"},
		{docformat.EnvoyName + " DNS over HTTPS 리스너", address(layout.DoHListenHost, layout.DoHListenPort),
			"policy 서비스가 " + code(envvar.ClientIDMetadataResolver.Name) + "에 묻는 " + code("POST "+layout.DoHResolverPath) + ", " +
				code(envvar.ClientIDMetadataNewDomainResolver.Name) + "에 묻는 " + code("POST "+layout.DoHNewDomainResolverPath) +
				"(그 변수 설정 시)"},
		{"Smokescreen", address(layout.ProxyHost, layout.ProxyPort),
			"Client ID Metadata Document와 클라이언트의 키를 가져오는 연결의 HTTP CONNECT 요청"},
		{"policy 서비스의 DNS 질의 받기", address(layout.ResolverHost, layout.ResolverPort) + "(UDP)",
			"Smokescreen의 이름 풀이(" + code(envvar.ClientIDMetadataResolver.Name) + " 설정 시)"},
	}
}

// Paths는 요청 경로마다 전달하는 대상 표다.
func Paths() [][]string {
	rows := [][]string{{"요청 경로", "전달 대상", "전달되는 경로"}}
	hydra := slices.Concat([]string{layout.HydraAuthPath, layout.HydraTokenPath}, layout.DiscoveryPaths, layout.HydraPaths)
	for _, path := range slices.Concat([]string{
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
	}, hydra, []string{
		"/oauth2/device/auth",
		layout.ReadyPath,
		layout.ReadyPath + "?x=1",
		layout.AlivePath,
		layout.AlivePath + "?x=1",
		"/",
	}) {
		p, _, _ := strings.Cut(path, "?")
		kratos, toKratos := layout.KratosPath(path)
		switch {
		case p == layout.AlivePath:
			rows = append(rows, []string{code(path), "없음(Envoy가 직접 응답)", "없음"})
		case toKratos:
			rows = append(rows, []string{code(path), "Kratos", code(kratos)})
		case p == layout.ReadyPath:
			rows = append(rows, []string{code(path),
				code(layout.AlivePath) + "가 200인 상태이면 Kratos, Kratos가 200으로 답하면 이어서 Hydra", code(path)})
		case layout.ToConsent(path):
			rows = append(rows, []string{code(path), docformat.ConsentName, code(path)})
		case slices.Contains(hydra, path):
			rows = append(rows, []string{code(path), "Hydra", code(path)})
		default:
			rows = append(rows, []string{code(path), "없음(Envoy가 404로 응답)", "없음"})
		}
	}
	return rows
}

// Headers는 Envoy가 지우거나 바꾸는 요청 헤더 표다.
func Headers() [][]string {
	rows := [][]string{{"요청 헤더", "Envoy의 처리", "대상 요청"}}
	for _, name := range layout.SettingsSubmitRemovedHeaders {
		rows = append(rows, []string{code(name), "제거", "Kratos로 가는 설정 변경의 GET 이외 요청"})
	}
	return rows
}

// Admin은 관리 경로가 전달하는 요청 표다.
func Admin() [][]string {
	rows := [][]string{{"메서드", "요청 경로", "전달 대상", "전달 경로", "쿼리 문자열", "요청"}}
	for _, op := range layout.AdminOperations {
		query := map[bool]string{true: "허용", false: "거부"}[op.Query]
		target := map[bool]string{true: "Hydra 관리 API", false: "Kratos 관리 API"}[op.Hydra]
		external := strings.TrimSuffix(layout.IdentityPrefix, "/") + op.Path
		rows = append(rows, []string{op.Method, code(external), target, code(op.Path), query, op.Description})
	}
	return rows
}

// AccessLog는 Envoy 접근 로그의 필드 표다.
func AccessLog() [][]string {
	rows := [][]string{{"필드", "값", "Envoy 형식"}}
	listener := "리스너 이름(공개 리스너 " + code("ingress") + ", 관리 리스너 " + code("admin") + ", 훅 리스너 " + code("kratos_hook") +
		", 클라이언트 정보 리스너 " + code("client_metadata") + ", DNS over HTTPS 리스너 " + code("doh") + ")"
	rows = append(rows, []string{code("listener"), listener, "고정 값"})
	for _, f := range envoyconfig.AccessLogFields {
		rows = append(rows, []string{code(f.Name), f.Description, code(f.Format)})
	}
	return rows
}
