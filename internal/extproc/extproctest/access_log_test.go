package extproctest

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
	"github.com/onprem-hipster-timer/auth/internal/whoami"
)

// syncBuffer는 스트림 처리와 테스트가 함께 읽고 쓰는 버퍼다.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) lines(t *testing.T) []map[string]any {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(b.buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("기록을 읽을 수 없음: %v: %s", err, line)
		}
		lines = append(lines, m)
	}
	return lines
}

func responseBody(body string, endOfStream bool) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_ResponseBody{
		ResponseBody: &extprocv3.HttpBody{Body: []byte(body), EndOfStream: endOfStream},
	}}
}

const (
	loginResponse        = `{"session_token":"ory_st_secret","session":{"id":"s1","identity":{"id":"identity-1","traits":{"email":"me@example.com"}}}}`
	registrationResponse = `{"identity":{"id":"identity-2","traits":{"email":"new@example.com"}},"session_token":"ory_st_secret","session":{"id":"s2","identity":{"id":"identity-2"}}}`
)

// answer는 method path 요청을 넘긴 뒤 Kratos가 status와 body로 답한 것처럼 응답 헤더·본문을 보낸다.
// 본문 단계의 답을 돌려준다(본문을 받지 않는 요청이면 nil).
func answer(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, status, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	resp := exchange(t, stream, fromIP(method, path, formType, "203.0.113.9", true))
	mode := resp.GetModeOverride()
	if resp.GetRequestHeaders() == nil {
		t.Fatalf("넘기지 않음: %v", resp)
	}
	if mode.GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_SEND {
		return nil
	}
	exchange(t, stream, responseHeaders(status))
	if mode.GetResponseBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED_PARTIAL {
		return nil
	}
	return exchange(t, stream, responseBody(body, true))
}

// recordKeys는 JSON 객체 한 줄의 최상위 키를 적힌 순서대로 돌려준다.
func recordKeys(t *testing.T, raw string) []string {
	t.Helper()
	var keys []string
	dec := jsontext.NewDecoder(strings.NewReader(raw))
	if _, err := dec.ReadToken(); err != nil {
		t.Fatal(err)
	}
	for dec.PeekKind() != '}' {
		key, err := dec.ReadToken()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key.String())
		if err := dec.SkipValue(); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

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
			if resp.GetResponseBody() == nil || resp.GetResponseBody().GetResponse() != nil {
				t.Fatalf("응답을 바꿈: %v", resp)
			}
			lines := out.lines(t)
			if len(lines) != 1 || lines[0]["audit"] != "account_access" || lines[0]["event"] != l.event ||
				lines[0]["identity_id"] != l.identityID || lines[0]["ip"] != "203.0.113.9" || lines[0]["at"] == nil {
				t.Fatalf("기록: %v", lines)
			}
			raw := out.buf.String()
			if strings.Contains(raw, "example.com") || strings.Contains(raw, "ory_st_secret") {
				t.Fatalf("기록에 다른 값이 있음: %s", raw)
			}
			if keys := recordKeys(t, raw); strings.Join(keys, ",") != "audit,event,identity_id,ip,at" {
				t.Fatalf("키 순서: %v", keys)
			}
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
			if resp := answer(t, stream, n.method, n.path, n.status, n.body); resp != nil && (resp.GetResponseBody() == nil || resp.GetResponseBody().GetResponse() != nil) {
				t.Fatalf("응답을 바꿈: %v", resp)
			}
			if lines := out.lines(t); len(lines) != 0 {
				t.Fatalf("기록: %v", lines)
			}
		})
	}
	t.Run("버퍼 한도를 넘어 일부만 온 200 로그인 응답 본문은 기록을 남기지 않고 바꾸지 않는다", func(t *testing.T) {
		out := &syncBuffer{}
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader})()
		exchange(t, stream, fromIP("POST", "/identity/self-service/login?flow=a", formType, "203.0.113.9", true))
		exchange(t, stream, responseHeaders("200"))
		resp := exchange(t, stream, responseBody(loginResponse, false))
		if resp.GetResponseBody() == nil || resp.GetResponseBody().GetResponse() != nil || len(out.lines(t)) != 0 {
			t.Fatalf("응답 %v, 기록 %v", resp, out.lines(t))
		}
	})
}

func TestProcessAccessRecordMode(t *testing.T) {
	for _, c := range []struct {
		name, path, contentType string
		endOfStream             bool
		requestBody             extprocconfigv3.ProcessingMode_BodySendMode
	}{
		{"본문 없는 로그인 POST는", "/identity/self-service/login?flow=a", formType, true, extprocconfigv3.ProcessingMode_NONE},
		{"본문을 모아 받는 가입 POST도 요청 헤더 단계에서", "/identity/self-service/registration?flow=a", jsonType, false, extprocconfigv3.ProcessingMode_BUFFERED},
	} {
		t.Run(c.name+" 응답 헤더를 받고 응답 본문을 버퍼 한도까지 모아 받는다", func(t *testing.T) {
			mode := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", c.path, c.contentType, c.endOfStream)).GetModeOverride()
			if mode.GetRequestBodyMode() != c.requestBody || mode.GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_SEND ||
				mode.GetResponseBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED_PARTIAL {
				t.Fatalf("처리 모드: %v", mode)
			}
		})
	}
}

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
	return streams(t, &extproc.Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader, Rules: policy.Rules{Sessions: whoami.New(httpServer.URL)}})()
}

func TestProcessAccessRecordHandOff(t *testing.T) {
	const cookie = "csrf_token_a=c2; ory_kratos_session=s1"
	t.Run("로그인에 Kratos가 Set-Cookie와 함께 422 browser_location_change_required로 답하면 그 쿠키로 whoami를 물어 세션의 identity로 기록을 한 줄 남긴다", func(t *testing.T) {
		kratos, out := &fakeWhoami{sessions: map[string]string{cookie: passwordSession}}, &syncBuffer{}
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
			kratos, out := &fakeWhoami{sessions: map[string]string{cookie: passwordSession}}, &syncBuffer{}
			answerWithCookies(t, newHandOffServer(t, kratos, out), n.status, n.setCookies, n.body)
			if len(kratos.calls()) != 0 || len(out.lines(t)) != 0 {
				t.Fatalf("whoami %d번, 기록 %v", len(kratos.calls()), out.lines(t))
			}
		})
	}
	t.Run("whoami가 세션을 찾지 못하면 기록을 남기지 않고 응답을 바꾸지 않는다", func(t *testing.T) {
		out := &syncBuffer{}
		resp := answerWithCookies(t, newHandOffServer(t, &fakeWhoami{}, out), "422", handOffSetCookies, handOffBody)
		if resp.GetResponseBody() == nil || resp.GetResponseBody().GetResponse() != nil || len(out.lines(t)) != 0 {
			t.Fatalf("응답 %v, 기록 %v", resp, out.lines(t))
		}
	})
	t.Run("Kratos에 닿지 않으면 기록을 남기지 않고 응답을 바꾸지 않는다", func(t *testing.T) {
		httpServer := httptest.NewServer(http.NotFoundHandler())
		httpServer.Close()
		out := &syncBuffer{}
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, AccessLog: out, Rules: policy.Rules{Sessions: whoami.New(httpServer.URL)}})()
		resp := answerWithCookies(t, stream, "422", handOffSetCookies, handOffBody)
		if resp.GetResponseBody() == nil || resp.GetResponseBody().GetResponse() != nil || len(out.lines(t)) != 0 {
			t.Fatalf("응답 %v, 기록 %v", resp, out.lines(t))
		}
	})
}
