package extproctest

import (
	"strings"
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

func TestProcessAccessRecordLogged(t *testing.T) {
	logged := []struct{ path, body, event, identityID string }{
		{"/identity/self-service/login?flow=a", loginResponse, "login", "identity-1"},
		{"/identity/self-service/registration?flow=a", registrationResponse, "registration", "identity-2"},
		{"/identity/self-service/registration?flow=a", `{"identity":{"id":"identity-3"}}`, "registration", "identity-3"},
		{"/identity/self-service/login/?flow=a", loginResponse, "login", "identity-1"},
	}
	for _, l := range logged {
		t.Run("POST "+l.path+"에 Kratos가 200으로 답하면 응답을 바꾸지 않고 "+l.identityID+"의 "+l.event+" 기록을 한 줄 남긴다", func(t *testing.T) {
			out := &syncBuffer{}
			stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader})()
			resp := answer(t, stream, "POST", l.path, "200", l.body)
			require.NotNil(t, resp.GetResponseBody(), "응답을 바꿈: %v", resp)
			require.Nil(t, resp.GetResponseBody().GetResponse(), "응답을 바꿈: %v", resp)
			lines := out.lines(t)
			require.Len(t, lines, 1, "기록 %v", lines)
			require.Equal(t, "account_access", lines[0]["audit"])
			require.Equal(t, l.event, lines[0]["event"])
			require.Equal(t, l.identityID, lines[0]["identity_id"])
			require.Equal(t, "203.0.113.9", lines[0]["ip"])
			require.NotNil(t, lines[0]["at"], "기록 %v", lines)
			raw := out.buf.String()
			require.NotContains(t, raw, "example.com")
			require.NotContains(t, raw, "ory_st_secret")
			require.Equal(t, "audit,event,identity_id,ip,at", strings.Join(recordKeys(t, raw), ","), "키 순서")
		})
	}
}

func TestProcessAccessRecordNotLogged(t *testing.T) {
	notLogged := []struct{ name, method, path, status, body string }{
		{"400 로그인", "POST", "/identity/self-service/login?flow=a", "400", `{"ui":{"messages":[]}}`},
		{"422 로그인", "POST", "/identity/self-service/login?flow=a", "422", `{"redirect_browser_to":"https://idp"}`},
		{"로그인 플로우 GET", "GET", "/identity/self-service/login/api", "200", `{"id":"flow-1","ui":{}}`},
		{"200 복구", "POST", "/identity/self-service/recovery?flow=a", "200", `{"identity":{"id":"identity-1"}}`},
		{"200 인증", "POST", "/identity/self-service/verification?flow=a", "200", `{"session":{"identity":{"id":"identity-1"}}}`},
		{"PUT 로그인", "PUT", "/identity/self-service/login?flow=a", "200", loginResponse},
		{"identity id가 없는 200 로그인", "POST", "/identity/self-service/login?flow=a", "200", `{"session":{"identity":{}}}`},
		{"JSON 배열인 200 로그인", "POST", "/identity/self-service/login?flow=a", "200", `["not","an","object"]`},
		{"JSON이 아닌 200 로그인", "POST", "/identity/self-service/login?flow=a", "200", `not json`},
	}
	for _, n := range notLogged {
		t.Run(n.name+" 응답은 기록을 남기지 않고 본문을 바꾸지 않는다", func(t *testing.T) {
			out := &syncBuffer{}
			stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader})()
			if resp := answer(t, stream, n.method, n.path, n.status, n.body); resp != nil {
				require.NotNil(t, resp.GetResponseBody(), "응답을 바꿈: %v", resp)
				require.Nil(t, resp.GetResponseBody().GetResponse(), "응답을 바꿈: %v", resp)
			}
			require.Empty(t, out.lines(t))
		})
	}
	t.Run("버퍼 한도를 넘어 일부만 온 200 로그인 응답 본문은 기록을 남기지 않고 바꾸지 않는다", func(t *testing.T) {
		out := &syncBuffer{}
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader})()
		submitForm(t, stream, "POST", "/identity/self-service/login?flow=a", "203.0.113.9")
		exchange(t, stream, responseHeaders("200"))
		resp := exchange(t, stream, responseBody(loginResponse, false))
		require.NotNil(t, resp.GetResponseBody(), "응답 %v", resp)
		require.Nil(t, resp.GetResponseBody().GetResponse(), "응답 %v", resp)
		require.Empty(t, out.lines(t))
	})
}

func TestProcessAccessRecordMode(t *testing.T) {
	for _, c := range []struct {
		name, path, contentType string
		endOfStream             bool
		requestBody             extprocconfigv3.ProcessingMode_BodySendMode
	}{
		{"본문을 모아 받는 로그인 POST는 요청 헤더 단계에서", "/identity/self-service/login?flow=a", formType, false, extprocconfigv3.ProcessingMode_BUFFERED},
		{"본문을 모아 받는 가입 POST도 요청 헤더 단계에서", "/identity/self-service/registration?flow=a", jsonType, false, extprocconfigv3.ProcessingMode_BUFFERED},
	} {
		t.Run(c.name+" 응답 헤더를 받고 응답 본문을 버퍼 한도까지 모아 받는다", func(t *testing.T) {
			mode := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", c.path, c.contentType, c.endOfStream)).GetModeOverride()
			require.Equal(t, c.requestBody, mode.GetRequestBodyMode(), "처리 모드 %v", mode)
			require.Equal(t, extprocconfigv3.ProcessingMode_SEND, mode.GetResponseHeaderMode(), "처리 모드 %v", mode)
			require.Equal(t, extprocconfigv3.ProcessingMode_BUFFERED_PARTIAL, mode.GetResponseBodyMode(), "처리 모드 %v", mode)
		})
	}
	t.Run("본문 없는 폼 로그인 POST는 method가 없어 요청 헤더 단계에서 400 invalid_method로 답하고 접근 기록을 남기지 않는다", func(t *testing.T) {
		out := &syncBuffer{}
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader})()
		assertInvalidMethod(t, exchange(t, stream, fromIP("POST", "/identity/self-service/login?flow=a", formType, "203.0.113.9", true)))
		require.Empty(t, out.lines(t))
	})
}
