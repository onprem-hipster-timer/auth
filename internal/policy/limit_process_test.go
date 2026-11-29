package policy

import (
	"strconv"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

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
		for i := range SubmitLimit {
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
		c.t = c.t.Add(SubmitWindow)
		exhaust(t, stream, "203.0.113.1")
	})
}
