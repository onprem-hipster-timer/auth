package policy

import (
	"strconv"
	"strings"
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/protobuf/types/known/structpb"
)

// clock은 테스트가 옮기는 시계다.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTestLimiter() (*SubmitLimiter, *clock) {
	c := &clock{t: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
	l := NewSubmitLimiter()
	l.now = c.now
	return l, c
}

// recordTimes는 key로 n번 세고 받은 수를 돌려준다.
func recordTimes(l *SubmitLimiter, key string, n int) int {
	allowed := 0
	for range n {
		if ok, _ := l.record(key, SubmitLimit); ok {
			allowed++
		}
	}
	return allowed
}

func TestSubmitLimiter(t *testing.T) {
	t.Run("같은 키로 60번까지 받고 61번째는 61초 뒤에 다시 하라며 거절한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		if n := recordTimes(l, "k", 60); n != 60 {
			t.Fatalf("받은 수 %d", n)
		}
		if ok, reset := l.record("k", SubmitLimit); ok || reset != 61 {
			t.Fatalf("61번째: %v, %d", ok, reset)
		}
	})
	t.Run("처음 받은 제출의 다시 할 때까지 남은 초는 61이다", func(t *testing.T) {
		l, _ := newTestLimiter()
		if ok, reset := l.record("k", SubmitLimit); !ok || reset != 61 {
			t.Fatalf("첫 제출: %v, %d", ok, reset)
		}
	})
	t.Run("60번 받은 뒤 10.5초가 지나 거절하면 남은 49.5초를 버림해 50초 뒤에 다시 하라고 한다", func(t *testing.T) {
		l, c := newTestLimiter()
		recordTimes(l, "k", 60)
		c.t = c.t.Add(10500 * time.Millisecond)
		if ok, reset := l.record("k", SubmitLimit); ok || reset != 50 {
			t.Fatalf("거절: %v, %d", ok, reset)
		}
	})
	t.Run("가장 오래된 제출에서 59.999초가 지나면 거절하고 1초 뒤에 다시 하라고 하며, 60초가 지나면 받는다", func(t *testing.T) {
		l, c := newTestLimiter()
		start := c.t
		recordTimes(l, "k", 60)
		c.t = start.Add(SubmitWindow - time.Millisecond)
		if ok, reset := l.record("k", SubmitLimit); ok || reset != 1 {
			t.Fatalf("59.999초: %v, %d", ok, reset)
		}
		c.t = start.Add(SubmitWindow)
		if n := recordTimes(l, "k", 61); n != 60 {
			t.Fatalf("60초 뒤 받은 수 %d", n)
		}
	})
	t.Run("거절한 제출은 세지 않아 받은 제출이 창을 벗어나면 다시 60번 받는다", func(t *testing.T) {
		l, c := newTestLimiter()
		start := c.t
		recordTimes(l, "k", 60)
		c.t = start.Add(30 * time.Second)
		if n := recordTimes(l, "k", 60); n != 0 {
			t.Fatalf("30초 뒤 받은 수 %d", n)
		}
		c.t = start.Add(SubmitWindow)
		if n := recordTimes(l, "k", 60); n != 60 {
			t.Fatalf("60초 뒤 받은 수 %d", n)
		}
	})
	t.Run("창은 미끄러져 30초 간격으로 30번씩 받은 뒤 60초가 지나면 앞의 30번만 빠진다", func(t *testing.T) {
		l, c := newTestLimiter()
		start := c.t
		recordTimes(l, "k", 30)
		c.t = start.Add(30 * time.Second)
		recordTimes(l, "k", 30)
		c.t = start.Add(SubmitWindow)
		if n := recordTimes(l, "k", 31); n != 30 {
			t.Fatalf("받은 수 %d", n)
		}
	})
	t.Run("한 키가 한도에 닿아도 다른 키는 받는다", func(t *testing.T) {
		l, _ := newTestLimiter()
		recordTimes(l, "a", 61)
		if ok, _ := l.record("b", SubmitLimit); !ok {
			t.Fatal("다른 키를 거절함")
		}
	})
	t.Run("창을 벗어난 키는 창 길이만큼 지난 뒤 다른 키를 셀 때 지운다", func(t *testing.T) {
		l, c := newTestLimiter()
		l.record("a", SubmitLimit)
		c.t = c.t.Add(SubmitWindow)
		l.record("b", SubmitLimit)
		if _, ok := l.requests["a"]; ok || len(l.requests) != 1 {
			t.Fatalf("남은 키: %v", l.requests)
		}
	})
}

func sourceAddress(address string) map[string]*structpb.Struct {
	return map[string]*structpb.Struct{"envoy.filters.http.ext_proc": {Fields: map[string]*structpb.Value{
		"source.address": structpb.NewStringValue(address),
	}}}
}

// 단위 테스트가 클라이언트 주소를 담는 헤더.
const testClientIPHeader = "x-client-ip"

func TestClientIP(t *testing.T) {
	cases := []struct {
		name    string
		headers *corev3.HeaderMap
		address string
		header  string
		want    string
	}{
		{"설정한 헤더의 값을 쓴다", headerMap("x-client-ip", "203.0.113.1"), "10.0.0.1:0", "x-client-ip", "203.0.113.1"},
		{"설정한 헤더 값에 쉼표가 있으면 마지막 항목을 앞뒤 공백 없이 쓴다", headerMap("x-client-ip", "198.51.100.9, \t203.0.113.1 "), "10.0.0.1:0", "x-client-ip", "203.0.113.1"},
		{"설정한 헤더 값이 IP가 아니어도 그대로 쓴다", headerMap("x-client-ip", "unknown"), "127.0.0.1:1", "x-client-ip", "unknown"},
		{"설정한 헤더가 없으면 source.address의 IP를 쓴다", headerMap("x-forwarded-for", "203.0.113.1"), "198.51.100.2:5123", "x-client-ip", "198.51.100.2"},
		{"설정한 헤더가 비면 source.address의 IP를 쓴다", headerMap("x-client-ip", ""), "198.51.100.2:5123", "x-client-ip", "198.51.100.2"},
		{"설정한 헤더의 마지막 항목이 비면 source.address의 IP를 쓴다", headerMap("x-client-ip", "203.0.113.1, "), "198.51.100.2:5123", "x-client-ip", "198.51.100.2"},
		{"헤더를 설정하지 않으면 X-Forwarded-For가 있어도 source.address의 IP를 쓴다", headerMap("x-forwarded-for", "203.0.113.1"), "198.51.100.2:5123", "", "198.51.100.2"},
		{"다른 헤더를 설정하면 X-Forwarded-For는 보지 않는다", headerMap("x-forwarded-for", "203.0.113.1", "x-client-ip", "203.0.113.2"), "10.0.0.1:0", "x-client-ip", "203.0.113.2"},
		{"IPv6 source.address의 IP를 쓴다", headerMap(), "[2001:db8::1]:5123", "", "2001:db8::1"},
		{"source.address에 포트가 없으면 그대로 쓴다", headerMap(), "198.51.100.2", "", "198.51.100.2"},
		{"헤더도 source.address도 없으면 빈 값이다", headerMap(), "", "x-client-ip", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := clientIP(c.headers, sourceAddress(c.address), c.header); got != c.want {
				t.Fatalf("clientIP = %q", got)
			}
		})
	}
}

// fromIP는 ip를 testClientIPHeader에 담은 요청 헤더다.
func fromIP(method, path, contentType, ip string, endOfStream bool) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", method, ":path", path, "content-type", contentType, testClientIPHeader, ip),
			EndOfStream: endOfStream,
		}},
		Attributes: sourceAddress("127.0.0.1:40000"),
	}
}

func assertRateLimited(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != 429 {
		t.Fatalf("429로 답하지 않음: %v", resp)
	}
	want := `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":61}`
	if string(immediate.GetBody()) != want {
		t.Fatalf("본문이 다름: %s", immediate.GetBody())
	}
	got := map[string]string{}
	for _, h := range immediate.GetHeaders().GetSetHeaders() {
		got[h.GetHeader().GetKey()] = string(h.GetHeader().GetRawValue())
	}
	wantHeaders := map[string]string{
		"content-type": "application/json", "retry-after": "61", "x-ratelimit-limit": "60",
		"x-ratelimit-remaining": "0", "x-ratelimit-reset": "61",
	}
	if len(got) != len(wantHeaders) {
		t.Fatalf("헤더가 다름: %v", got)
	}
	for k, v := range wantHeaders {
		if got[k] != v {
			t.Fatalf("헤더가 다름: %v", got)
		}
	}
}

func TestProcessLimit(t *testing.T) {
	// exhaust는 ip로 POST /self-service/login/api를 60번 보내 한도를 채운다
	exhaust := func(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, ip string) {
		t.Helper()
		for i := range 60 {
			if resp := exchange(t, stream(), fromIP("POST", "/identity/self-service/login/api", "", ip, true)); resp.GetRequestHeaders() == nil {
				t.Fatalf("%d번째 제출을 거절함: %v", i+1, resp)
			}
		}
	}
	newServer := func() *Server {
		l, _ := newTestLimiter()
		return &Server{Courier: &fakeCourier{}, Limiter: l, ClientIPHeader: testClientIPHeader}
	}

	t.Run("같은 IP의 POST는 60번까지 넘기고 61번째는 429로 답한다", func(t *testing.T) {
		stream := streams(t, newServer())
		exhaust(t, stream, "203.0.113.1")
		assertRateLimited(t, exchange(t, stream(), fromIP("POST", "/identity/sessions/x", "", "203.0.113.1", true)))
	})
	others := []struct{ method, path string }{
		{"GET", "/identity/self-service/login?flow=a"},
		{"PUT", "/identity/self-service/login/api"},
		{"PATCH", "/identity/self-service/login/api"},
		{"DELETE", "/identity/self-service/logout/api"},
	}
	for _, o := range others {
		t.Run("POST 한도에 닿은 IP도 "+o.method+" 제출은 따로 세어 넘긴다", func(t *testing.T) {
			stream := streams(t, newServer())
			exhaust(t, stream, "203.0.113.1")
			if resp := exchange(t, stream(), fromIP(o.method, o.path, formType, "203.0.113.1", true)); resp.GetRequestHeaders() == nil {
				t.Fatalf("거절함: %v", resp)
			}
		})
	}
	t.Run("클라이언트 주소 헤더의 앞쪽 값이 달라도 마지막 값이 같으면 같은 IP로 센다", func(t *testing.T) {
		stream := streams(t, newServer())
		exhaust(t, stream, "203.0.113.1")
		assertRateLimited(t, exchange(t, stream(), fromIP("POST", "/identity/x", "", "10.0.0.9, 203.0.113.1", true)))
	})
	t.Run("클라이언트 주소 헤더를 정하면 X-Forwarded-For가 달라도 같은 IP로 센다", func(t *testing.T) {
		stream := streams(t, newServer())
		exhaust(t, stream, "203.0.113.1")
		req := fromIP("POST", "/identity/x", "", "203.0.113.1", true)
		req.GetRequestHeaders().Headers.Headers = append(req.GetRequestHeaders().Headers.Headers, headerMap("x-forwarded-for", "198.51.100.77").Headers...)
		assertRateLimited(t, exchange(t, stream(), req))
	})
	t.Run("클라이언트 주소 헤더를 정하지 않으면 헤더 값과 상관없이 연결한 쪽 주소로 센다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		for i := range SubmitLimit {
			if resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113."+strconv.Itoa(i), true)); resp.GetRequestHeaders() == nil {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		assertRateLimited(t, exchange(t, stream(), fromIP("POST", "/identity/x", "", "198.51.100.1", true)))
	})
	t.Run("한 IP가 한도에 닿아도 다른 IP의 제출은 넘긴다", func(t *testing.T) {
		stream := streams(t, newServer())
		exhaust(t, stream, "203.0.113.1")
		if resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.2", true)); resp.GetRequestHeaders() == nil {
			t.Fatalf("다른 IP를 거절함: %v", resp)
		}
	})
	t.Run("X-Forwarded-For가 없는 제출은 source.address의 IP로 센다", func(t *testing.T) {
		stream := streams(t, newServer())
		exhaust(t, stream, "127.0.0.1")
		assertRateLimited(t, exchange(t, stream(), requestHeadersFrom("POST", "/identity/x", "127.0.0.1:50000")))
	})
	notCounted := []struct{ name, method, path string }{
		{"설정 POST", "POST", "/identity/self-service/settings?flow=a"},
		{"검사하지 않는 경로의 GET", "GET", "/identity/sessions/whoami"},
		{"HEAD", "HEAD", "/identity/self-service/login/api"},
		{"OPTIONS", "OPTIONS", "/identity/self-service/login/api"},
		{"Hydra로 가는 POST", "POST", "/oauth2/token"},
	}
	for _, n := range notCounted {
		t.Run(n.name+"는 IP로 세지 않아 POST 한도에 닿은 IP에서 61번 보내도 429로 답하지 않는다", func(t *testing.T) {
			stream := streams(t, newServer())
			exhaust(t, stream, "203.0.113.1")
			for range 61 {
				if resp := exchange(t, stream(), fromIP(n.method, n.path, formType, "203.0.113.1", true)); resp.GetImmediateResponse().GetStatus().GetCode() == 429 {
					t.Fatalf("429로 답함: %v", resp)
				}
			}
		})
	}
	t.Run("검사하는 제출 경로의 GET은 61번째를 429로 답한다", func(t *testing.T) {
		stream := streams(t, newServer())
		for range 60 {
			exchange(t, stream(), fromIP("GET", "/identity/self-service/verification?flow=a&code=1", "", "203.0.113.1", true))
		}
		assertRateLimited(t, exchange(t, stream(), fromIP("GET", "/identity/self-service/verification?flow=a", "", "203.0.113.1", true)))
	})
	t.Run("한도를 넘은 제출은 쿼리 문자열 규칙에도 걸려도 429로 답한다", func(t *testing.T) {
		stream := streams(t, newServer())
		exhaust(t, stream, "203.0.113.1")
		assertRateLimited(t, exchange(t, stream(), fromIP("POST", "/identity/self-service/recovery?flow=a&email=x", formType, "203.0.113.1", true)))
	})
	t.Run("한도를 넘은 본문 있는 소셜 로그인 제출은 깨진 본문이어도 본문을 받은 뒤 429로 답한다", func(t *testing.T) {
		stream := streams(t, newServer())
		exhaust(t, stream, "203.0.113.1")
		s := stream()
		if resp := exchange(t, s, fromIP("POST", "/identity/self-service/login?flow=a", jsonType, "203.0.113.1", false)); resp.GetRequestHeaders() == nil {
			t.Fatalf("요청 헤더에서 답함: %v", resp)
		}
		assertRateLimited(t, exchange(t, s, requestBody(`{"method":`)))
	})
	t.Run("Limiter가 없으면 같은 IP의 61번째 POST도 넘긴다", func(t *testing.T) {
		stream := streams(t, &Server{Courier: &fakeCourier{}})
		exhaust(t, stream, "203.0.113.1")
		if resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true)); resp.GetRequestHeaders() == nil {
			t.Fatalf("거절함: %v", resp)
		}
	})
	t.Run("POST 한도에 닿은 IP도 60초가 지나면 다시 60번 넘긴다", func(t *testing.T) {
		l, c := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		exhaust(t, stream, "203.0.113.1")
		c.t = c.t.Add(SubmitWindow)
		exhaust(t, stream, "203.0.113.1")
	})
}

func requestHeadersFrom(method, path, address string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers: headerMap(":method", method, ":path", path), EndOfStream: true,
		}},
		Attributes: sourceAddress(address),
	}
}

func TestNormalizeIdentifier(t *testing.T) {
	cases := []struct{ name, value, want string }{
		{"대문자는 소문자로 바꾼다", "Member@Example.COM", "member@example.com"},
		{"앞뒤의 ASCII 공백 여섯 가지를 뗀다", " \t\n\v\f\rmember@example.com\r\f\v\n\t ", "member@example.com"},
		{"U+001C~U+001F는 떼지 않는다", "\x1cmember@example.com\x1f", "\x1cmember@example.com\x1f"},
		{"가운데 공백은 남긴다", "mem ber@example.com", "mem ber@example.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := normalizeIdentifier(c.value); got != c.want {
				t.Fatalf("normalizeIdentifier(%q) = %q", c.value, got)
			}
		})
	}
}

func TestIdentifierKey(t *testing.T) {
	login := func(contentType, body string) (string, bool) {
		return identifierKey(&request{method: "POST", submitPath: "/self-service/login", contentType: contentType, clientIP: "203.0.113.1"}, []byte(body))
	}
	plain, _ := login(jsonType, `{"identifier":"info@mail.test"}`)
	t.Run("키에는 식별자 대신 해시가 들어간다", func(t *testing.T) {
		if strings.Contains(plain, "info") || strings.Contains(plain, "mail.test") || !strings.HasPrefix(plain, "POST 203.0.113.1 ") {
			t.Fatalf("키: %q", plain)
		}
	})
	same := []struct{ name, contentType, body string }{
		{"대문자 식별자", jsonType, `{"identifier":"INFO@MAIL.TEST"}`},
		{"앞뒤 공백이 있는 식별자", jsonType, `{"identifier":"\t info@mail.test \n"}`},
		{"password_identifier", jsonType, `{"password_identifier":"Info@Mail.Test"}`},
		{"폼의 대문자 키", formType, "Identifier=info%40mail.test"},
	}
	for _, c := range same {
		t.Run(c.name+"는 같은 키다", func(t *testing.T) {
			if key, ok := login(c.contentType, c.body); !ok || key != plain {
				t.Fatalf("키 %q, %v", key, ok)
			}
		})
	}
	blank, _ := login(jsonType, `{"identifier":""}`)
	oneSlot := []struct{ name, contentType, body string }{
		{"식별자가 둘", jsonType, `{"identifier":"a@example.com","password_identifier":"b@example.com"}`},
		{"폼 식별자가 둘", formType, "identifier=a&password_identifier=b"},
		{"ſ로 쓴 식별자 키까지 식별자가 둘", jsonType, `{"identifier":"a@example.com","paſſword_identifier":"b@example.com"}`},
		{"수 식별자", jsonType, `{"identifier":123}`},
		{"배열 식별자", jsonType, `{"identifier":["a@example.com"]}`},
		{"객체 식별자", jsonType, `{"identifier":{"address":"a@example.com"}}`},
	}
	for _, c := range oneSlot {
		t.Run(c.name+"는 빈 식별자와 같은 한 칸으로 센다", func(t *testing.T) {
			if key, ok := login(c.contentType, c.body); !ok || key != blank || key == plain {
				t.Fatalf("키 %q, %v", key, ok)
			}
		})
	}
	for _, body := range []string{`{"method":"password"}`, `{"identifier":null}`} {
		t.Run(body+"는 식별자로 세지 않는다", func(t *testing.T) {
			if _, ok := login(jsonType, body); ok {
				t.Fatal("셈")
			}
		})
	}
	t.Run("같은 식별자라도 제출 경로·메서드·IP가 다르면 다른 키다", func(t *testing.T) {
		recovery, _ := identifierKey(&request{method: "POST", submitPath: "/self-service/recovery", contentType: jsonType, clientIP: "203.0.113.1"}, []byte(`{"email":"info@mail.test"}`))
		put, _ := identifierKey(&request{method: "PUT", submitPath: "/self-service/login", contentType: jsonType, clientIP: "203.0.113.1"}, []byte(`{"identifier":"info@mail.test"}`))
		other, _ := identifierKey(&request{method: "POST", submitPath: "/self-service/login", contentType: jsonType, clientIP: "203.0.113.2"}, []byte(`{"identifier":"info@mail.test"}`))
		if recovery == plain || put == plain || other == plain {
			t.Fatal("같은 키")
		}
	})
	t.Run("설정 제출은 식별자로 세지 않는다", func(t *testing.T) {
		if _, ok := identifierKey(&request{method: "POST", submitPath: "/self-service/settings", contentType: jsonType}, []byte(`{"traits":{"email":"a@b.c"}}`)); ok {
			t.Fatal("셈")
		}
	})
}

// loginFrom은 ip가 identifier로 로그인 제출 하나를 보내고 그 답을 돌려준다.
func loginFrom(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, path, ip, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	s := stream()
	if resp := exchange(t, s, fromIP("POST", path, jsonType, ip, false)); resp.GetRequestHeaders() == nil {
		return resp
	}
	return exchange(t, s, requestBody(body))
}

func TestProcessIdentifierLimit(t *testing.T) {
	newStreams := func(t *testing.T) (func() extprocv3.ExternalProcessor_ProcessClient, *clock) {
		l, c := newTestLimiter()
		return streams(t, &Server{Courier: &fakeCourier{}, Limiter: l, ClientIPHeader: testClientIPHeader}), c
	}
	passed := func(resp *extprocv3.ProcessingResponse) bool { return resp.GetRequestBody() != nil }
	member := `{"method":"password","identifier":"member@example.com","password":"x"}`

	t.Run("같은 IP의 같은 식별자 로그인은 5번까지 넘기고 6번째는 한도 5의 429로 답한다", func(t *testing.T) {
		stream, _ := newStreams(t)
		for i := range 5 {
			if resp := loginFrom(t, stream, "/identity/self-service/login?flow=a", "203.0.113.1", member); !passed(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		resp := loginFrom(t, stream, "/identity/self-service/login?flow=a", "203.0.113.1", member)
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || header(&corev3.HeaderMap{Headers: headerValues(resp)}, "x-ratelimit-limit") != "5" {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("경로 표기와 식별자 표기가 달라도 같은 제출 경로·식별자면 함께 센다", func(t *testing.T) {
		stream, _ := newStreams(t)
		bodies := []string{member, `{"identifier":"MEMBER@example.com"}`, `{"identifier":" member@example.com\t"}`, `{"password_identifier":"member@example.com"}`, member}
		paths := []string{"/identity/self-service/login", "/identity/self-service/login/", "/identity/Self-Service/Login", "/identity/self-service/login?flow=b", "/identity/self-service/login"}
		for i := range 5 {
			if resp := loginFrom(t, stream, paths[i], "203.0.113.1", bodies[i]); !passed(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", member); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("한 식별자가 한도에 닿아도 다른 식별자, 다른 IP, 다른 제출 경로는 넘긴다", func(t *testing.T) {
		stream, _ := newStreams(t)
		for range 5 {
			loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", member)
		}
		others := []struct{ path, ip, body string }{
			{"/identity/self-service/login", "203.0.113.1", `{"identifier":"other@example.com"}`},
			{"/identity/self-service/login", "203.0.113.2", member},
			{"/identity/self-service/recovery", "203.0.113.1", `{"method":"code","email":"member@example.com"}`},
		}
		for _, o := range others {
			if resp := loginFrom(t, stream, o.path, o.ip, o.body); !passed(resp) {
				t.Fatalf("%+v를 거절함: %v", o, resp)
			}
		}
	})
	t.Run("한도에 닿은 식별자도 60초가 지나면 다시 넘긴다", func(t *testing.T) {
		stream, c := newStreams(t)
		for range 5 {
			loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", member)
		}
		c.t = c.t.Add(SubmitWindow)
		if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", member); !passed(resp) {
			t.Fatalf("거절함: %v", resp)
		}
	})
	t.Run("식별자가 없는 가입 제출은 식별자로 세지 않아 10번 넘긴다", func(t *testing.T) {
		stream, _ := newStreams(t)
		for i := range 10 {
			if resp := loginFrom(t, stream, "/identity/self-service/registration", "203.0.113.1", `{"method":"oidc","provider":"google"}`); !passed(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
	})
	t.Run("ASCII 밖의 식별자로 거절한 제출은 식별자로 세지 않는다", func(t *testing.T) {
		stream, _ := newStreams(t)
		for range 5 {
			assertInvalidIdentifier(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"İnfo@mail.test"}`))
		}
		for i := range 5 {
			if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"info@mail.test"}`); !passed(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
	})
	t.Run("본문의 표현으로 거절한 제출은 식별자로 세지 않는다", func(t *testing.T) {
		stream, _ := newStreams(t)
		for range 5 {
			assertUnreadableBody(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"info@mail.test","traits.email":"x"}`))
		}
		if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"info@mail.test"}`); !passed(resp) {
			t.Fatalf("거절함: %v", resp)
		}
	})
	t.Run("쿼리 문자열 규칙으로 거절한 제출도 식별자로 세어 6번째는 429로 답한다", func(t *testing.T) {
		stream, _ := newStreams(t)
		for range 5 {
			assertUnreadableBody(t, loginFrom(t, stream, "/identity/self-service/login?flow=a&x=1", "203.0.113.1", member))
		}
		if resp := loginFrom(t, stream, "/identity/self-service/login?flow=a&x=1", "203.0.113.1", member); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("IP 한도에 걸린 로그인 제출은 식별자 한도보다 먼저 한도 60의 429로 답한다", func(t *testing.T) {
		stream, _ := newStreams(t)
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", member))
	})
}

func headerValues(resp *extprocv3.ProcessingResponse) []*corev3.HeaderValue {
	var values []*corev3.HeaderValue
	for _, h := range resp.GetImmediateResponse().GetHeaders().GetSetHeaders() {
		values = append(values, h.GetHeader())
	}
	return values
}
