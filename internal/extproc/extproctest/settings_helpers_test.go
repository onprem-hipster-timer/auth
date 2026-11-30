package extproctest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const (
	recoverySession          = `{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"code_recovery"}]}`
	passwordSession          = `{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"password"}]}`
	refreshedRecoverySession = `{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"code_recovery"},{"method":"password"}]}`
	passwordChange           = `{"method":"password","password":"New-Pass-123"}`
)

// newSettingsServer는 whoami를 Kratos로 쓰는 Server를 띄워 스트림을 여는 함수를 돌려준다.
func newSettingsServer(t *testing.T, kratos *fakeWhoami, limiter *policy.Rules) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	httpServer := httptest.NewServer(kratos)
	t.Cleanup(httpServer.Close)
	server := &extproc.Server{Courier: &fakeCourier{}}
	if limiter != nil {
		server.Rules = *limiter
	}
	server.Rules.Sessions = whoami.New(httpServer.URL)
	return streams(t, server)
}

// settingsSubmit은 token과 함께 설정 제출 하나를 보내고 그 답을 돌려준다.
func settingsSubmit(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, contentType, token, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	req := &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(
			":method", method, ":path", path, "content-type", contentType, "x-session-token", token,
			"authorization", "Bearer other", "x-forwarded-for", "203.0.113.1",
		)}},
		Attributes: sourceAddress("127.0.0.1:40000"),
	}
	resp := exchange(t, stream, req)
	if resp.GetRequestHeaders() == nil {
		return resp
	}
	return exchange(t, stream, requestBody(body))
}

func assertForbidden(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, policy.Response{Status: http.StatusForbidden, Body: `{"error":{"id":"settings_require_email_recovery",` +
		`"code":403,"status":"Forbidden","reason":"비밀번호는 메일로 받은 코드로 본인 확인을 마친 뒤에만 바꿀 수 있습니다."}}`})
}

// assertRefusedBeforeWhoami는 sessions로 응답하는 whoami에 X-Session-Token token과 body의 설정 제출을 보내면 whoami를
// 호출하지 않고 403으로 응답하는지 검사한다.
func assertRefusedBeforeWhoami(t *testing.T, sessions map[string]string, token, body string) {
	t.Helper()
	kratos := &fakeWhoami{sessions: sessions}
	assertForbidden(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, token, body))
	require.Empty(t, kratos.calls(), "whoami 요청")
}

func assertPassed(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	require.NotNil(t, resp.GetRequestBody(), "넘기지 않음: %v", resp)
	require.Nil(t, resp.GetRequestBody().GetResponse().GetBodyMutation(), "넘기지 않음: %v", resp)
}

const settingsPath = "/identity/self-service/settings?flow=a"
