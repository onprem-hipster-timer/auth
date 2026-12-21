//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/mailhook"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

const (
	password    = "Kx9!vQ2#mPz7Lw4$"
	newPassword = "Rt5@wN8!cLq3Zy6&"
)

// newSettingsFlow는 token의 세션으로 API 설정 플로우를 만들고 그 id를 돌려준다.
func newSettingsFlow(t *testing.T, token string) string {
	t.Helper()
	resp := send(t, "GET", "/identity/self-service/settings/api", http.Header{"Accept": {"application/json"}, "X-Session-Token": {token}}, "")
	var flow struct{ ID string }
	require.NoError(t, resp.err, "설정 플로우를 만들지 못함: %+v", resp)
	require.Equal(t, 200, resp.status, "설정 플로우를 만들지 못함: %+v", resp)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &flow), "설정 플로우를 만들지 못함: %+v", resp)
	require.NotEmpty(t, flow.ID, "설정 플로우를 만들지 못함: %+v", resp)
	return flow.ID
}

// getJSON은 url의 JSON 응답을 out에 읽는다.
func getJSON(t *testing.T, url string, out any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", url, nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.NoError(t, json.NewDecoder(resp.Body).Decode(out), url)
}

// startKratosPolicy는 게스트 규칙을 켠 policy 서비스와 CONSENT_UI_URL 없는 인가 서비스(startConsent)를 띄우고 Envoy가
// policy 서비스를 거쳐 Kratos로 답할 때까지 기다린다. KRATOS_HOOK_URL이 있으면 hook-client(startHookClient),
// CLIENT_ID_METADATA_ENABLED이면 Smokescreen 자리(startSmokescreen)도 띄운다.
// 기록용 siteverify를 돌려준다. 테스트가 끝나면 모두 멈춘다.
func startKratosPolicy(t *testing.T) *siteverify {
	t.Helper()
	startConsent(t)
	turnstile, verifyURL := newSiteverify(t)
	policyServer := extproc.NewGRPCServer(&extproc.Server{
		Courier: &mailhook.Hook{},
		Rules:   policyRules(verifyURL),
		Issuer:  testIssuer,
	})
	policyListener := listen(t, layout.PolicyPort)
	go func() { _ = policyServer.Serve(policyListener) }()
	t.Cleanup(policyServer.Stop)
	if envvar.KratosHookURL.Value() != "" {
		startHookClient(t)
	}
	startSmokescreen(t)
	waitForEnvoy(t, "/identity/health/ready")
	return turnstile
}

const unreadableBodyJSON = `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`

// newFlow는 API 플로우(kind: login, registration)를 만들고 그 id를 돌려준다.
func newFlow(t *testing.T, kind string) string {
	t.Helper()
	resp := send(t, "GET", "/identity/self-service/"+kind+"/api", http.Header{"Accept": {"application/json"}}, "")
	var flow struct{ ID string }
	require.NoError(t, resp.err, "%s 플로우를 만들지 못함: %+v", kind, resp)
	require.Equal(t, 200, resp.status, "%s 플로우를 만들지 못함: %+v", kind, resp)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &flow), "%s 플로우를 만들지 못함: %+v", kind, resp)
	require.NotEmpty(t, flow.ID, "%s 플로우를 만들지 못함: %+v", kind, resp)
	return flow.ID
}

// submit은 JSON 본문을 header와 함께 POST한다.
func submit(t *testing.T, path string, header http.Header, body string) reply {
	t.Helper()
	if header == nil {
		header = http.Header{}
	}
	header.Set("Content-Type", "application/json")
	header.Set("Accept", "application/json")
	resp := send(t, "POST", path, header, body)
	require.NoError(t, resp.err)
	return resp
}

func sessionToken(body string) string {
	var data struct {
		SessionToken string `json:"session_token"`
	}
	if json.Unmarshal([]byte(body), &data) != nil {
		return ""
	}
	return data.SessionToken
}

// passwordBody는 길이가 size인 비밀번호를 담은 JSON 로그인 본문이다. 키는 policy가 넘기는 순서대로 둔다.
func passwordBody(size int) string {
	return `{"identifier":"member@example.com","method":"password","password":"` + strings.Repeat("p", size) + `"}`
}
