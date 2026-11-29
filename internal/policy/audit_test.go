package policy

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"sync"
	"testing"
	"time"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

func TestWriteAccessRecord(t *testing.T) {
	t.Run("기록은 audit, event, identity_id, ip, at 순서의 JSON 한 줄이다", func(t *testing.T) {
		var out bytes.Buffer
		if err := writeAccessRecord(&out, "login", "identity-1", "203.0.113.1", time.Date(2026, 11, 29, 1, 2, 3, 456789000, time.UTC)); err != nil {
			t.Fatal(err)
		}
		want := `{"audit":"account_access","event":"login","identity_id":"identity-1","ip":"203.0.113.1","at":"2026-11-29T01:02:03.456789+00:00"}` + "\n"
		if out.String() != want {
			t.Fatalf("기록: %q", out.String())
		}
	})
	t.Run("IP가 비면 null이고, 마이크로초가 0이면 소수 자리를 쓰지 않으며, 다른 시간대도 UTC로 쓴다", func(t *testing.T) {
		var out bytes.Buffer
		if err := writeAccessRecord(&out, "registration", "identity-2", "", time.Date(2026, 11, 29, 10, 2, 3, 999, time.FixedZone("KST", 9*3600))); err != nil {
			t.Fatal(err)
		}
		want := `{"audit":"account_access","event":"registration","identity_id":"identity-2","ip":null,"at":"2026-11-29T01:02:03+00:00"}` + "\n"
		if out.String() != want {
			t.Fatalf("기록: %q", out.String())
		}
	})
	t.Run("마이크로초는 여섯 자리를 채운다", func(t *testing.T) {
		if got := isoformat(time.Date(2026, 1, 2, 3, 4, 5, 120000000, time.UTC)); got != "2026-01-02T03:04:05.120000+00:00" {
			t.Fatalf("at: %q", got)
		}
	})
}

func TestResponseIdentityID(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"로그인 응답은 session.identity.id다", `{"session_token":"t","session":{"identity":{"id":"identity-1"}}}`, "identity-1"},
		{"session과 identity가 다르면 session.identity.id다", `{"identity":{"id":"b"},"session":{"identity":{"id":"a"}}}`, "a"},
		{"session이 없으면 identity.id다", `{"identity":{"id":"identity-3"}}`, "identity-3"},
		{"session.identity.id가 비면 identity.id다", `{"session":{"identity":{"id":""}},"identity":{"id":"c"}}`, "c"},
		{"identity에 id가 없으면 빈 값이다", `{"session":{"identity":{}}}`, ""},
		{"id가 문자열이 아니면 빈 값이다", `{"identity":{"id":1}}`, ""},
		{"JSON 배열이면 빈 값이다", `["not","an","object"]`, ""},
		{"JSON이 아니면 빈 값이다", `not json`, ""},
		{"본문이 비면 빈 값이다", ``, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := responseIdentityID([]byte(c.body)); got != c.want {
				t.Fatalf("responseIdentityID = %q", got)
			}
		})
	}
}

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
			stream := streams(t, &Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader})()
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
			stream := streams(t, &Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader})()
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
		stream := streams(t, &Server{Courier: &fakeCourier{}, AccessLog: out, ClientIPHeader: testClientIPHeader})()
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
