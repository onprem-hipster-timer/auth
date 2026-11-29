package policy

import (
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/protobuf/types/known/structpb"
)

// clock은 테스트가 옮기는 시계다
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTestLimiter() (*SubmitLimiter, *clock) {
	c := &clock{t: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
	l := NewSubmitLimiter()
	l.now = c.now
	return l, c
}

// recordTimes는 key로 n번 세고 받은 수를 돌려준다
func recordTimes(l *SubmitLimiter, key string, n int) int {
	allowed := 0
	for range n {
		if ok, _ := l.record(key, submitLimit); ok {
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
		if ok, reset := l.record("k", submitLimit); ok || reset != 61 {
			t.Fatalf("61번째: %v, %d", ok, reset)
		}
	})
	t.Run("처음 받은 제출의 다시 할 때까지 남은 초는 61이다", func(t *testing.T) {
		l, _ := newTestLimiter()
		if ok, reset := l.record("k", submitLimit); !ok || reset != 61 {
			t.Fatalf("첫 제출: %v, %d", ok, reset)
		}
	})
	t.Run("60번 받은 뒤 10.5초가 지나 거절하면 남은 49.5초를 버림해 50초 뒤에 다시 하라고 한다", func(t *testing.T) {
		l, c := newTestLimiter()
		recordTimes(l, "k", 60)
		c.t = c.t.Add(10500 * time.Millisecond)
		if ok, reset := l.record("k", submitLimit); ok || reset != 50 {
			t.Fatalf("거절: %v, %d", ok, reset)
		}
	})
	t.Run("가장 오래된 제출에서 59.999초가 지나면 거절하고 1초 뒤에 다시 하라고 하며, 60초가 지나면 받는다", func(t *testing.T) {
		l, c := newTestLimiter()
		start := c.t
		recordTimes(l, "k", 60)
		c.t = start.Add(submitWindow - time.Millisecond)
		if ok, reset := l.record("k", submitLimit); ok || reset != 1 {
			t.Fatalf("59.999초: %v, %d", ok, reset)
		}
		c.t = start.Add(submitWindow)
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
		c.t = start.Add(submitWindow)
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
		c.t = start.Add(submitWindow)
		if n := recordTimes(l, "k", 31); n != 30 {
			t.Fatalf("받은 수 %d", n)
		}
	})
	t.Run("한 키가 한도에 닿아도 다른 키는 받는다", func(t *testing.T) {
		l, _ := newTestLimiter()
		recordTimes(l, "a", 61)
		if ok, _ := l.record("b", submitLimit); !ok {
			t.Fatal("다른 키를 거절함")
		}
	})
	t.Run("창을 벗어난 키는 창 길이만큼 지난 뒤 다른 키를 셀 때 지운다", func(t *testing.T) {
		l, c := newTestLimiter()
		l.record("a", submitLimit)
		c.t = c.t.Add(submitWindow)
		l.record("b", submitLimit)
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

func TestClientIP(t *testing.T) {
	cases := []struct {
		name    string
		headers *corev3.HeaderMap
		address string
		want    string
	}{
		{"X-Forwarded-For의 맨 왼쪽 값을 쓴다", headerMap("x-forwarded-for", "203.0.113.1, 10.0.0.1"), "10.0.0.1:0", "203.0.113.1"},
		{"X-Forwarded-For 값의 앞뒤 공백은 뗀다", headerMap("x-forwarded-for", " \t203.0.113.1 ,10.0.0.1"), "10.0.0.1:0", "203.0.113.1"},
		{"X-Forwarded-For 값이 IP가 아니어도 그대로 쓴다", headerMap("x-forwarded-for", "unknown"), "127.0.0.1:1", "unknown"},
		{"X-Forwarded-For가 없으면 source.address의 IP를 쓴다", headerMap(), "198.51.100.2:5123", "198.51.100.2"},
		{"X-Forwarded-For가 없으면 IPv6 source.address의 IP를 쓴다", headerMap(), "[2001:db8::1]:5123", "2001:db8::1"},
		{"X-Forwarded-For의 맨 왼쪽 값이 비면 source.address의 IP를 쓴다", headerMap("x-forwarded-for", " , 10.0.0.1"), "10.0.0.1:0", "10.0.0.1"},
		{"source.address에 포트가 없으면 그대로 쓴다", headerMap(), "198.51.100.2", "198.51.100.2"},
		{"X-Forwarded-For도 source.address도 없으면 빈 값이다", headerMap(), "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := clientIP(c.headers, sourceAddress(c.address)); got != c.want {
				t.Fatalf("clientIP = %q", got)
			}
		})
	}
}

// fromIP는 ip가 X-Forwarded-For로 보낸 요청 헤더다
func fromIP(method, path, contentType, ip string, endOfStream bool) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", method, ":path", path, "content-type", contentType, "x-forwarded-for", ip),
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
		return &Server{Courier: &fakeCourier{}, Limiter: l}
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
	t.Run("X-Forwarded-For 뒤쪽 값이 달라도 맨 왼쪽 IP가 같으면 같은 IP로 센다", func(t *testing.T) {
		stream := streams(t, newServer())
		exhaust(t, stream, "203.0.113.1")
		assertRateLimited(t, exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1, 10.0.0.9", true)))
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
		t.Run(n.name+"는 세지 않아 POST 한도에 닿은 IP에서 61번 보내도 넘긴다", func(t *testing.T) {
			stream := streams(t, newServer())
			exhaust(t, stream, "203.0.113.1")
			for range 61 {
				if resp := exchange(t, stream(), fromIP(n.method, n.path, formType, "203.0.113.1", true)); resp.GetRequestHeaders() == nil {
					t.Fatalf("거절함: %v", resp)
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
		c.t = c.t.Add(submitWindow)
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
