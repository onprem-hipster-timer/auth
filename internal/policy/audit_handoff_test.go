package policy

import (
	"net/http"
	"net/http/httptest"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

// handOffBody는 브라우저 로그인 플로우가 Hydra의 로그인 요청을 수락한 뒤 Kratos가 답하는 422 본문이다.
const handOffBody = `{"error":{"id":"browser_location_change_required","code":422,"status":"Unprocessable Entity"},` +
	`"redirect_browser_to":"https://auth.example.com/oauth2/auth?login_verifier=v"}`

// handOffSetCookies는 로그인에 성공한 브라우저 플로우 응답의 Set-Cookie 값이다.
var handOffSetCookies = []string{
	"csrf_token_a=c2; Path=/; Max-Age=31536000; HttpOnly; Secure; SameSite=Lax",
	"ory_kratos_session=s1; Path=/; Max-Age=2591999; HttpOnly; Secure; SameSite=Lax",
}

// answerWithCookies는 로그인 POST를 넘긴 뒤 Kratos가 status, setCookies, body로 답한 것처럼 응답 헤더·본문을 보내고 본문 단계의 답을 돌려준다.
func answerWithCookies(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, status string, setCookies []string, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	exchange(t, stream, fromIP("POST", "/identity/self-service/login?flow=a", formType, "203.0.113.9", true))
	pairs := []string{":status", status}
	for _, c := range setCookies {
		pairs = append(pairs, "set-cookie", c)
	}
	exchange(t, stream, &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_ResponseHeaders{
		ResponseHeaders: &extprocv3.HttpHeaders{Headers: headerMap(pairs...)},
	}})
	return exchange(t, stream, responseBody(body, true))
}

// newHandOffServer는 kratos를 whoami로 쓰고 접근 기록을 out에 남기는 Server를 띄워 스트림 하나를 연다.
func newHandOffServer(t *testing.T, kratos http.Handler, out *syncBuffer) extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	httpServer := httptest.NewServer(kratos)
	t.Cleanup(httpServer.Close)
	return streams(t, &Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader, Sessions: NewSessionLookup(httpServer.URL)})()
}

func TestProcessAccessRecordHandOff(t *testing.T) {
	const cookie = "csrf_token_a=c2; ory_kratos_session=s1"
	t.Run("로그인에 Kratos가 Set-Cookie와 함께 422 browser_location_change_required로 답하면 그 쿠키로 whoami를 물어 세션의 identity로 기록을 한 줄 남긴다", func(t *testing.T) {
		kratos, out := &whoami{sessions: map[string]string{cookie: passwordSession}}, &syncBuffer{}
		resp := answerWithCookies(t, newHandOffServer(t, kratos, out), "422", handOffSetCookies, handOffBody)
		if resp.GetResponseBody() == nil || resp.GetResponseBody().GetResponse() != nil {
			t.Fatalf("응답을 바꿈: %v", resp)
		}
		calls := kratos.calls()
		if len(calls) != 1 || calls[0].Header.Get("Cookie") != cookie || calls[0].Header.Values("X-Session-Token") != nil {
			t.Fatalf("whoami 요청: %+v", calls)
		}
		lines := out.lines(t)
		if len(lines) != 1 || lines[0]["event"] != "login" || lines[0]["identity_id"] != "identity-1" || lines[0]["ip"] != "203.0.113.9" {
			t.Fatalf("기록: %v", lines)
		}
	})
	notLogged := []struct {
		name, status string
		setCookies   []string
		body         string
	}{
		{"Set-Cookie가 없는 422 browser_location_change_required", "422", nil, handOffBody},
		{"다른 error.id의 422", "422", handOffSetCookies, `{"error":{"id":"self_service_flow_return_to_forbidden"}}`},
		{"Set-Cookie가 있는 400", "400", handOffSetCookies, handOffBody},
	}
	for _, n := range notLogged {
		t.Run(n.name+" 응답은 whoami를 묻지 않고 기록을 남기지 않는다", func(t *testing.T) {
			kratos, out := &whoami{sessions: map[string]string{cookie: passwordSession}}, &syncBuffer{}
			answerWithCookies(t, newHandOffServer(t, kratos, out), n.status, n.setCookies, n.body)
			if len(kratos.calls()) != 0 || len(out.lines(t)) != 0 {
				t.Fatalf("whoami %d번, 기록 %v", len(kratos.calls()), out.lines(t))
			}
		})
	}
	t.Run("whoami가 세션을 찾지 못하면 기록을 남기지 않고 응답을 바꾸지 않는다", func(t *testing.T) {
		out := &syncBuffer{}
		resp := answerWithCookies(t, newHandOffServer(t, &whoami{}, out), "422", handOffSetCookies, handOffBody)
		if resp.GetResponseBody() == nil || resp.GetResponseBody().GetResponse() != nil || len(out.lines(t)) != 0 {
			t.Fatalf("응답 %v, 기록 %v", resp, out.lines(t))
		}
	})
	t.Run("Kratos에 닿지 않으면 기록을 남기지 않고 응답을 바꾸지 않는다", func(t *testing.T) {
		httpServer := httptest.NewServer(http.NotFoundHandler())
		httpServer.Close()
		out := &syncBuffer{}
		stream := streams(t, &Server{Courier: &fakeCourier{}, AccessLog: out, Sessions: NewSessionLookup(httpServer.URL)})()
		resp := answerWithCookies(t, stream, "422", handOffSetCookies, handOffBody)
		if resp.GetResponseBody() == nil || resp.GetResponseBody().GetResponse() != nil || len(out.lines(t)) != 0 {
			t.Fatalf("응답 %v, 기록 %v", resp, out.lines(t))
		}
	})
}
