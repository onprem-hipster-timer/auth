package policy

import (
	"strconv"
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/protobuf/types/known/structpb"
)

// newTestLimiter는 newTestStore로 세는 SubmitLimiter다.
func newTestLimiter() (*SubmitLimiter, *clock) {
	s, c := newTestStore()
	return NewSubmitLimiter(s, DefaultLimits), c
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

func requestHeadersFrom(method, path, address string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers: headerMap(":method", method, ":path", path), EndOfStream: true,
		}},
		Attributes: sourceAddress(address),
	}
}

func headerValues(resp *extprocv3.ProcessingResponse) []*corev3.HeaderValue {
	var values []*corev3.HeaderValue
	for _, h := range resp.GetImmediateResponse().GetHeaders().GetSetHeaders() {
		values = append(values, h.GetHeader())
	}
	return values
}

// exhaust는 ip로 POST /self-service/login/api를 60번 보내 한도를 채운다.
func exhaust(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, ip string) {
	t.Helper()
	for i := range 60 {
		if resp := exchange(t, stream(), fromIP("POST", "/identity/self-service/login/api", "", ip, true)); resp.GetRequestHeaders() == nil {
			t.Fatalf("%d번째 제출을 거절함: %v", i+1, resp)
		}
	}
}

// newLimitedServer는 testClientIPHeader로 클라이언트 주소를 읽고 제출을 세는 Server다.
func newLimitedServer() *Server {
	l, _ := newTestLimiter()
	return &Server{Courier: &fakeCourier{}, Limiter: l, ClientIPHeader: testClientIPHeader}
}

func TestProcessLimit(t *testing.T) {
	t.Run("같은 IP의 POST는 60번까지 넘기고 61번째는 429로 답한다", func(t *testing.T) {
		stream := streams(t, newLimitedServer())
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
			stream := streams(t, newLimitedServer())
			exhaust(t, stream, "203.0.113.1")
			if resp := exchange(t, stream(), fromIP(o.method, o.path, formType, "203.0.113.1", true)); resp.GetRequestHeaders() == nil {
				t.Fatalf("거절함: %v", resp)
			}
		})
	}
	t.Run("클라이언트 주소 헤더의 앞쪽 값이 달라도 마지막 값이 같으면 같은 IP로 센다", func(t *testing.T) {
		stream := streams(t, newLimitedServer())
		exhaust(t, stream, "203.0.113.1")
		assertRateLimited(t, exchange(t, stream(), fromIP("POST", "/identity/x", "", "10.0.0.9, 203.0.113.1", true)))
	})
	t.Run("클라이언트 주소 헤더를 정하면 X-Forwarded-For가 달라도 같은 IP로 센다", func(t *testing.T) {
		stream := streams(t, newLimitedServer())
		exhaust(t, stream, "203.0.113.1")
		req := fromIP("POST", "/identity/x", "", "203.0.113.1", true)
		req.GetRequestHeaders().Headers.Headers = append(req.GetRequestHeaders().Headers.Headers, headerMap("x-forwarded-for", "198.51.100.77").Headers...)
		assertRateLimited(t, exchange(t, stream(), req))
	})
	t.Run("클라이언트 주소 헤더를 정하지 않으면 헤더 값과 상관없이 연결한 쪽 주소로 센다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		for i := range DefaultLimits.PerIP {
			if resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113."+strconv.Itoa(i), true)); resp.GetRequestHeaders() == nil {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		assertRateLimited(t, exchange(t, stream(), fromIP("POST", "/identity/x", "", "198.51.100.1", true)))
	})
	t.Run("한 IP가 한도에 닿아도 다른 IP의 제출은 넘긴다", func(t *testing.T) {
		stream := streams(t, newLimitedServer())
		exhaust(t, stream, "203.0.113.1")
		if resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.2", true)); resp.GetRequestHeaders() == nil {
			t.Fatalf("다른 IP를 거절함: %v", resp)
		}
	})
	t.Run("X-Forwarded-For가 없는 제출은 source.address의 IP로 센다", func(t *testing.T) {
		stream := streams(t, newLimitedServer())
		exhaust(t, stream, "127.0.0.1")
		assertRateLimited(t, exchange(t, stream(), requestHeadersFrom("POST", "/identity/x", "127.0.0.1:50000")))
	})
}

func TestProcessLimitNotCounted(t *testing.T) {
	notCounted := []struct{ name, method, path string }{
		{"설정 POST", "POST", "/identity/self-service/settings?flow=a"},
		{"검사하지 않는 경로의 GET", "GET", "/identity/sessions/whoami"},
		{"HEAD", "HEAD", "/identity/self-service/login/api"},
		{"OPTIONS", "OPTIONS", "/identity/self-service/login/api"},
		{"Hydra로 가는 POST", "POST", "/oauth2/token"},
	}
	for _, n := range notCounted {
		t.Run(n.name+"는 IP로 세지 않아 POST 한도에 닿은 IP에서 61번 보내도 429로 답하지 않는다", func(t *testing.T) {
			stream := streams(t, newLimitedServer())
			exhaust(t, stream, "203.0.113.1")
			for range 61 {
				if resp := exchange(t, stream(), fromIP(n.method, n.path, formType, "203.0.113.1", true)); resp.GetImmediateResponse().GetStatus().GetCode() == 429 {
					t.Fatalf("429로 답함: %v", resp)
				}
			}
		})
	}
	t.Run("검사하는 제출 경로의 GET은 61번째를 429로 답한다", func(t *testing.T) {
		stream := streams(t, newLimitedServer())
		for range 60 {
			exchange(t, stream(), fromIP("GET", "/identity/self-service/verification?flow=a&code=1", "", "203.0.113.1", true))
		}
		assertRateLimited(t, exchange(t, stream(), fromIP("GET", "/identity/self-service/verification?flow=a", "", "203.0.113.1", true)))
	})
	t.Run("한도를 넘은 제출은 쿼리 문자열 규칙에도 걸려도 429로 답한다", func(t *testing.T) {
		stream := streams(t, newLimitedServer())
		exhaust(t, stream, "203.0.113.1")
		assertRateLimited(t, exchange(t, stream(), fromIP("POST", "/identity/self-service/recovery?flow=a&email=x", formType, "203.0.113.1", true)))
	})
}

func TestProcessLimitBodyAndWindow(t *testing.T) {
	t.Run("한도를 넘은 본문 있는 소셜 로그인 제출은 깨진 본문이어도 본문을 받은 뒤 429로 답한다", func(t *testing.T) {
		stream := streams(t, newLimitedServer())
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
		c.t = c.t.Add(DefaultLimits.Window)
		exhaust(t, stream, "203.0.113.1")
	})
}

func TestProcessConfiguredLimits(t *testing.T) {
	s, _ := newTestStore()
	limits := Limits{PerIP: 2, PerIdentifier: 1, PerIdentity: 1, Window: 10 * time.Second}
	stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: NewSubmitLimiter(s, limits), ClientIPHeader: testClientIPHeader})
	t.Run("IP별 허용 횟수를 2로 설정하면 세 번째 POST는 집계 기간과 허용 횟수를 담은 429로 답한다", func(t *testing.T) {
		for i := range 2 {
			if resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true)); resp.GetRequestHeaders() == nil {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		immediate := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true)).GetImmediateResponse()
		got := map[string]string{}
		for _, h := range immediate.GetHeaders().GetSetHeaders() {
			got[h.GetHeader().GetKey()] = string(h.GetHeader().GetRawValue())
		}
		if immediate.GetStatus().GetCode() != 429 || got["x-ratelimit-limit"] != "2" || got["retry-after"] != "11" {
			t.Fatalf("응답 %v, 헤더 %v", immediate, got)
		}
	})
	t.Run("식별자별 허용 횟수를 1로 설정하면 같은 식별자의 두 번째 로그인 제출은 429로 답한다", func(t *testing.T) {
		body := `{"method":"password","identifier":"a@example.com"}`
		if resp := submitBody(t, stream(), "/identity/self-service/login?flow=a", jsonType, body); resp.GetRequestBody() == nil {
			t.Fatalf("첫 제출을 거절함: %v", resp)
		}
		if resp := submitBody(t, stream(), "/identity/self-service/login?flow=a", jsonType, body); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("두 번째 제출 응답: %v", resp)
		}
	})
	t.Run("identity별 허용 횟수를 1로 설정하면 같은 identity의 두 번째 설정 제출은 429로 답한다", func(t *testing.T) {
		store, _ := newTestStore()
		settings := newSettingsServer(t, &whoami{sessions: map[string]string{"st": recoverySession}}, NewSubmitLimiter(store, limits))
		assertPassed(t, settingsSubmit(t, settings(), "POST", "st", passwordChange))
		if resp := settingsSubmit(t, settings(), "POST", "st", passwordChange); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("두 번째 제출 응답: %v", resp)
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

// newIdentifierLimitStreams는 testClientIPHeader로 클라이언트 주소를 읽고 제출을 세는 Server를 띄우고, 그 Limiter의 시계를
// 돌려준다.
func newIdentifierLimitStreams(t *testing.T) (func() extprocv3.ExternalProcessor_ProcessClient, *clock) {
	t.Helper()
	l, c := newTestLimiter()
	return streams(t, &Server{Courier: &fakeCourier{}, Limiter: l, ClientIPHeader: testClientIPHeader}), c
}

// passedBody는 본문 단계에서 거절하지 않고 넘겼는지 답한다.
func passedBody(resp *extprocv3.ProcessingResponse) bool { return resp.GetRequestBody() != nil }

const memberLogin = `{"method":"password","identifier":"member@example.com","password":"x"}`

func TestProcessIdentifierLimit(t *testing.T) {
	t.Run("같은 IP의 같은 식별자 로그인은 5번까지 넘기고 6번째는 한도 5의 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for i := range 5 {
			if resp := loginFrom(t, stream, "/identity/self-service/login?flow=a", "203.0.113.1", memberLogin); !passedBody(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		resp := loginFrom(t, stream, "/identity/self-service/login?flow=a", "203.0.113.1", memberLogin)
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || header(&corev3.HeaderMap{Headers: headerValues(resp)}, "x-ratelimit-limit") != "5" {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("경로 표기와 식별자 표기가 달라도 같은 제출 경로·식별자면 함께 센다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		bodies := []string{memberLogin, `{"identifier":"MEMBER@example.com"}`, `{"identifier":" member@example.com\t"}`, `{"password_identifier":"member@example.com"}`, memberLogin}
		paths := []string{"/identity/self-service/login", "/identity/self-service/login/", "/identity/Self-Service/Login", "/identity/self-service/login?flow=b", "/identity/self-service/login"}
		for i := range 5 {
			if resp := loginFrom(t, stream, paths[i], "203.0.113.1", bodies[i]); !passedBody(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("한 식별자가 한도에 닿아도 다른 식별자, 다른 IP, 다른 제출 경로는 넘긴다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin)
		}
		others := []struct{ path, ip, body string }{
			{"/identity/self-service/login", "203.0.113.1", `{"identifier":"other@example.com"}`},
			{"/identity/self-service/login", "203.0.113.2", memberLogin},
			{"/identity/self-service/recovery", "203.0.113.1", `{"method":"code","email":"member@example.com"}`},
		}
		for _, o := range others {
			if resp := loginFrom(t, stream, o.path, o.ip, o.body); !passedBody(resp) {
				t.Fatalf("%+v를 거절함: %v", o, resp)
			}
		}
	})
	t.Run("한도에 닿은 식별자도 60초가 지나면 다시 넘긴다", func(t *testing.T) {
		stream, c := newIdentifierLimitStreams(t)
		for range 5 {
			loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin)
		}
		c.t = c.t.Add(DefaultLimits.Window)
		if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin); !passedBody(resp) {
			t.Fatalf("거절함: %v", resp)
		}
	})
}

func TestProcessIdentifierLimitNotCounted(t *testing.T) {
	t.Run("식별자가 없는 가입 제출은 식별자로 세지 않아 10번 넘긴다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for i := range 10 {
			if resp := loginFrom(t, stream, "/identity/self-service/registration", "203.0.113.1", `{"method":"oidc","provider":"example"}`); !passedBody(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
	})
	t.Run("ASCII 밖의 식별자로 거절한 제출은 식별자로 세지 않는다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertInvalidIdentifier(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"İnfo@mail.test"}`))
		}
		for i := range 5 {
			if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"info@mail.test"}`); !passedBody(resp) {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
	})
	t.Run("본문의 표현으로 거절한 제출은 식별자로 세지 않는다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertUnreadableBody(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"info@mail.test","traits.email":"x"}`))
		}
		if resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"info@mail.test"}`); !passedBody(resp) {
			t.Fatalf("거절함: %v", resp)
		}
	})
	t.Run("쿼리 문자열 규칙으로 거절한 제출도 식별자로 세어 6번째는 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertUnreadableBody(t, loginFrom(t, stream, "/identity/self-service/login?flow=a&x=1", "203.0.113.1", memberLogin))
		}
		if resp := loginFrom(t, stream, "/identity/self-service/login?flow=a&x=1", "203.0.113.1", memberLogin); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("IP 한도에 걸린 로그인 제출은 식별자 한도보다 먼저 한도 60의 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin))
	})
}
