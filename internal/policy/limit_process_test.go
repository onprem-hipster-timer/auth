package policy

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
	"testing"
	"time"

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

// failingStore는 fails가 참인 키에 오류를 돌려주고, 아니면 받는 LimitStore다.
type failingStore struct {
	fails func(key string) bool
	calls int
}

func (s *failingStore) Record(_ context.Context, key string, _ int, _ time.Duration) (bool, int, error) {
	s.calls++
	if s.fails(key) {
		return false, 0, errors.New("저장소에 닿지 않음")
	}
	return true, 1, nil
}

// captureLog는 테스트가 끝날 때까지 log의 출력을 모아 돌려준다.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &buf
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
		if resp := submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, body); resp.GetRequestBody() == nil {
			t.Fatalf("첫 제출을 거절함: %v", resp)
		}
		if resp := submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, body); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("두 번째 제출 응답: %v", resp)
		}
	})
	t.Run("identity별 허용 횟수를 1로 설정하면 같은 identity의 두 번째 설정 제출은 429로 답한다", func(t *testing.T) {
		store, _ := newTestStore()
		settings := newSettingsServer(t, &whoami{sessions: map[string]string{"st": recoverySession}}, NewSubmitLimiter(store, limits))
		assertPassed(t, settingsSubmit(t, settings(), "POST", settingsPath, jsonType, "st", passwordChange))
		if resp := settingsSubmit(t, settings(), "POST", settingsPath, jsonType, "st", passwordChange); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("두 번째 제출 응답: %v", resp)
		}
	})
}

func assertLimitStoreUnavailable(t *testing.T, resp *extprocv3.ProcessingResponse, logged *bytes.Buffer) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != 502 || string(immediate.GetBody()) != unavailableJSON {
		t.Fatalf("502로 답하지 않음: %v", resp)
	}
	if n := strings.Count(logged.String(), "요청 한도 저장소를 쓸 수 없음"); n != 1 {
		t.Fatalf("로그 %d줄: %q", n, logged.String())
	}
}

func TestProcessLimitStoreError(t *testing.T) {
	t.Run("저장소가 오류를 돌려주면 POST를 Kratos로 넘기지 않고 502로 답하며 로그를 한 줄 남긴다", func(t *testing.T) {
		store := &failingStore{fails: func(string) bool { return true }}
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: NewSubmitLimiter(store, DefaultLimits)})
		logged := captureLog(t)
		assertLimitStoreUnavailable(t, exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true)), logged)
		if store.calls != 1 {
			t.Fatalf("저장소를 %d번 부름", store.calls)
		}
	})
	t.Run("식별자를 셀 때 저장소가 오류를 돌려주면 로그인 제출을 본문을 받은 뒤 502로 답하며 로그를 한 줄 남긴다", func(t *testing.T) {
		store := &failingStore{fails: func(key string) bool { return strings.Contains(key, " identifier ") }}
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: NewSubmitLimiter(store, DefaultLimits)})
		logged := captureLog(t)
		resp := submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, `{"method":"password","identifier":"a@example.com"}`)
		assertLimitStoreUnavailable(t, resp, logged)
	})
	t.Run("저장소가 받으면 제출을 넘긴다", func(t *testing.T) {
		store := &failingStore{fails: func(string) bool { return false }}
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: NewSubmitLimiter(store, DefaultLimits)})
		if resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true)); resp.GetRequestHeaders() == nil {
			t.Fatalf("거절함: %v", resp)
		}
	})
}
