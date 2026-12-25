// Package checks는 policy 서비스의 검사 순서, 응답, 요청 제한, Turnstile 값, 제출 경로와 제출 본문 필드의 표를 만든다.
package checks

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/clientid/smokescreen"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// RateLimits는 요청 제한의 집계 단위, 대상 요청, 기본 허용 횟수 표다.
func RateLimits() [][]string {
	l := envoyconfig.DefaultRateLimit
	refill := func(n int) string {
		return strconv.Itoa(n) + "회까지 연달아, " + seconds(l.Window) + "마다 " + strconv.Itoa(n) + "회씩 고르게 다시 채움"
	}
	setting := func(v envvar.Var) string {
		return code(v.Name) + ", " + code(envvar.RateLimitWindow.Name)
	}
	return [][]string{
		{"집계 단위", "대상 요청", "기본 허용 횟수", "환경 변수"},
		{"클라이언트 IP", envoyconfig.AddressLimitRequests, "IP마다 " + refill(l.PerAddress), setting(envvar.RateLimitPerIP)},
		{"메서드, 제출 경로, 식별자", envoyconfig.IdentifierLimitRequests, "식별자마다 " + refill(l.PerIdentifier),
			setting(envvar.RateLimitPerIdentifier)},
		{"모든 클라이언트 합계", code(layout.ReadyPath) + " 요청. Kratos와 Hydra에 묻기 전에 센다",
			strconv.Itoa(layout.ReadyLimitBurst) + "회까지 연달아, " + seconds(layout.ReadyLimitInterval) + "마다 1회씩 다시 채움", "없음"},
	}
}

// TurnstileValues는 Turnstile 확인의 값 표다.
func TurnstileValues() [][]string {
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

// Checks는 policy 서비스의 검사 단계 표다.
func Checks() [][]string {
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

// Flow는 steps의 순서를 Mermaid 순서도로 그린 코드 블록이다. 단계를 checksFlowRow개씩 왼쪽에서 오른쪽으로 잇고, 그 줄을
// 위에서 아래로 쌓는다. 줄마다 테두리와 제목이 보이지 않는 subgraph로 두고 subgraph끼리 이어야 Mermaid가 줄 안의 방향을 따른다.
// 단계마다 이름, 거부 응답(한 줄에 하나), 관련 환경 변수를 적는다.
func Flow(steps []policy.CheckStep) string {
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

// Responses는 policy 서비스와 Envoy 요청 제한이 답하는 오류 응답 표다.
func Responses() [][]string {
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
	// Envoy의 요청 제한이 답하는 응답(internal/config/envoyconfig)
	limited := apierror.RateLimited.Template()
	body := strings.ReplaceAll(limited.Body, "%d", "<Retry-After 값>")
	return append(rows, []string{strconv.Itoa(limited.Status), code(body)})
}

// keysRefill은 1초마다 n번씩 채워지는 키 요청 상한의 설명이다.
func keysRefill(n int) string {
	return count(n) + "회까지 연달아, 1초마다 " + count(n) + "회씩 고르게 다시 채움"
}

// ClientIDMetadataValues는 URL client_id의 문서와 키를 받아 확인할 때의 상한 표다.
func ClientIDMetadataValues() [][]string {
	return [][]string{
		{"항목", "값"},
		{"`client_id` 주소의 최대 길이", count(clientid.MaxURLLength) + "자"},
		{"호스트의 최대 길이와 라벨(점으로 나눈 부분)의 최대 개수", count(clientid.MaxHostLength) + "자, " +
			count(clientid.MaxHostLabels) + "개"},
		{"라벨 하나의 최대 길이", count(clientid.MaxLabelLength) + "자"},
		{"받지 않는 호스트 접미사", codes(clientid.RefusedHostSuffixes())},
		{"문서 주소에 연결하는 포트", "443"},
		{"문서 하나를 받는 시간", "프록시와 TLS 연결 " + seconds(clientid.ConnectTimeout) + ", 기다리는 시간을 포함한 전체 " +
			seconds(clientid.FetchTimeout)},
		{"문서 본문의 최대 크기", count(clientid.MaxBodyBytes) + "바이트"},
		{"동시에 받는 문서의 최대 개수", count(clientid.MaxConcurrentFetches) + "개"},
		{"1분 동안 새로 받는 문서의 최대 개수(모든 클라이언트 합계)", count(clientid.MaxFetchesPerMinute) + "개"},
		{"1분 동안 새로 받는 문서의 최대 개수(등록 가능 도메인마다, 하위 도메인 합계)", count(clientid.MaxFetchesPerDomainPerMinute) + "개"},
		{"도메인마다 센 수를 기억하는 도메인의 최대 개수(초과 시 가장 오래전에 쓴 것부터 삭제)", count(clientid.MaxTrackedDomains) + "개"},
		{"`jwks_uri`의 키 집합 하나를 받는 시간(프록시와 TLS 연결 포함)", seconds(layout.ClientKeysTimeout)},
		{"키 집합 응답 본문의 최대 크기", count(layout.ClientKeysMaxBytes) + "바이트"},
		{"키 요청(`jwks_uri`의 호스트와 포트마다)", keysRefill(layout.ClientKeysPerHost)},
		{"키 요청(모든 클라이언트 합계)", keysRefill(layout.ClientKeysTotal)},
		{"키 요청을 세는 호스트와 포트 조합의 최대 개수(초과 시 가장 오래 요청하지 않은 것부터 삭제)",
			count(layout.ClientKeysLimitHosts) + "개"},
		{"`redirect_uris`의 최대 개수와 항목의 최대 길이", count(clientid.MaxRedirectURIs) + "개, " +
			count(clientid.MaxRedirectURILength) + "바이트"},
		{"`client_name`의 최대 길이", count(clientid.MaxClientNameLength) + "자"},
		{"받은 문서를 다시 쓰는 최소 시간과 최대 시간", seconds(oauthflow.MinCacheAge) + ", " + seconds(oauthflow.MaxCacheAge)},
		{"기억하는 문서의 최대 개수(초과 시 먼저 만료되는 것부터 삭제)", count(oauthflow.MaxCachedClients) + "개"},
		{"Hydra 관리 API 호출 시간", "연결 " + seconds(oauthflow.HydraConnectTimeout) + ", 응답 " +
			seconds(oauthflow.HydraResponseTimeout)},
	}
}

// ClientIDRefusedRanges는 URL client_id의 문서와 키를 받을 때 연결하지 않는 대역 표다. IPv4를 담은 IPv6 대역(::ffff:0:0/96)은
// 그 IPv4 주소로 확인하므로 싣지 않는다.
func ClientIDRefusedRanges() [][]string {
	var v4, v6 []string
	for _, p := range smokescreen.RefusedRanges() {
		switch {
		case p.Addr().Is4():
			v4 = append(v4, p.String())
		case !p.Addr().Is4In6():
			v6 = append(v6, p.String())
		}
	}
	return [][]string{
		{"종류", "연결하지 않는 대역"},
		{"IPv4", codes(v4)},
		{"IPv6", codes(v6)},
	}
}

// codes는 values를 하나씩 코드로 써서 쉼표로 이은 것이다.
func codes(values []string) string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = code(v)
	}
	return strings.Join(out, ", ")
}
