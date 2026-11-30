package extproctest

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
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/ratelimit"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// clock은 테스트가 옮기는 시계다.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// newTestStore는 시계를 c로 둔 MemoryStore다.
func newTestStore() (*ratelimit.MemoryStore, *clock) {
	c := &clock{t: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
	s := ratelimit.NewMemoryStore(ratelimit.WithClock(c.now))
	return s, c
}

// newTestLimiter는 newTestStore로 DefaultLimits만큼 세는 Rules다.
func newTestLimiter() (*policy.Rules, *clock) {
	s, c := newTestStore()
	return &policy.Rules{Counter: s, Limits: policy.DefaultLimits}, c
}

func assertRateLimited(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	require.Equal(t, 429, int(immediate.GetStatus().GetCode()), "429로 답하지 않음: %v", resp)
	want := `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":61}`
	require.Equal(t, want, string(immediate.GetBody()))
	got := map[string]string{}
	for _, h := range immediate.GetHeaders().GetSetHeaders() {
		got[h.GetHeader().GetKey()] = string(h.GetHeader().GetRawValue())
	}
	wantHeaders := map[string]string{
		"content-type": "application/json", "retry-after": "61", "x-ratelimit-limit": "60",
		"x-ratelimit-remaining": "0", "x-ratelimit-reset": "61",
	}
	require.Len(t, got, len(wantHeaders), "헤더 %v", got)
	for k, v := range wantHeaders {
		require.Equal(t, v, got[k], "헤더 %v", got)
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

// exhaust는 ip로 POST /self-service/login/api를 60번 보내 한도를 채운다.
func exhaust(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, ip string) {
	t.Helper()
	for i := range 60 {
		resp := exchange(t, stream(), fromIP("POST", "/identity/self-service/login/api", "", ip, true))
		require.NotNil(t, resp.GetRequestHeaders(), "%d번째 제출을 거절함: %v", i+1, resp)
	}
}

// newLimitedServer는 testClientIPHeader로 클라이언트 주소를 읽고 제출을 세는 Server다.
func newLimitedServer() *extproc.Server {
	l, _ := newTestLimiter()
	return &extproc.Server{Courier: &fakeCourier{}, Rules: *l, ClientIPHeader: testClientIPHeader}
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
			resp := exchange(t, stream(), fromIP(o.method, o.path, formType, "203.0.113.1", true))
			require.NotNil(t, resp.GetRequestHeaders(), "거절함: %v", resp)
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
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: *l})
		for i := range policy.DefaultLimits.PerIP {
			resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113."+strconv.Itoa(i), true))
			require.NotNil(t, resp.GetRequestHeaders(), "%d번째를 거절함: %v", i+1, resp)
		}
		assertRateLimited(t, exchange(t, stream(), fromIP("POST", "/identity/x", "", "198.51.100.1", true)))
	})
	t.Run("한 IP가 한도에 닿아도 다른 IP의 제출은 넘긴다", func(t *testing.T) {
		stream := streams(t, newLimitedServer())
		exhaust(t, stream, "203.0.113.1")
		resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.2", true))
		require.NotNil(t, resp.GetRequestHeaders(), "다른 IP를 거절함: %v", resp)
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
				resp := exchange(t, stream(), fromIP(n.method, n.path, formType, "203.0.113.1", true))
				require.NotEqual(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "429로 답함: %v", resp)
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
		resp := exchange(t, s, fromIP("POST", "/identity/self-service/login?flow=a", jsonType, "203.0.113.1", false))
		require.NotNil(t, resp.GetRequestHeaders(), "요청 헤더에서 답함: %v", resp)
		assertRateLimited(t, exchange(t, s, requestBody(`{"method":`)))
	})
	t.Run("Counter가 없으면 같은 IP의 61번째 POST도 넘긴다", func(t *testing.T) {
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}})
		exhaust(t, stream, "203.0.113.1")
		resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		require.NotNil(t, resp.GetRequestHeaders(), "거절함: %v", resp)
	})
	t.Run("POST 한도에 닿은 IP도 60초가 지나면 다시 60번 넘긴다", func(t *testing.T) {
		l, c := newTestLimiter()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: *l})
		exhaust(t, stream, "203.0.113.1")
		c.t = c.t.Add(policy.DefaultLimits.Window)
		exhaust(t, stream, "203.0.113.1")
	})
}

// failingStore는 fails가 참인 키에 오류를 돌려주고, 아니면 받는 Counter다.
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
	limits := policy.Limits{PerIP: 2, PerIdentifier: 1, PerIdentity: 1, Window: 10 * time.Second}
	stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Counter: s, Limits: limits}, ClientIPHeader: testClientIPHeader})
	t.Run("IP별 허용 횟수를 2로 설정하면 세 번째 POST는 집계 기간과 허용 횟수를 담은 429로 답한다", func(t *testing.T) {
		for i := range 2 {
			resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
			require.NotNil(t, resp.GetRequestHeaders(), "%d번째를 거절함: %v", i+1, resp)
		}
		immediate := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true)).GetImmediateResponse()
		got := map[string]string{}
		for _, h := range immediate.GetHeaders().GetSetHeaders() {
			got[h.GetHeader().GetKey()] = string(h.GetHeader().GetRawValue())
		}
		require.Equal(t, 429, int(immediate.GetStatus().GetCode()), "응답 %v", immediate)
		require.Equal(t, "2", got["x-ratelimit-limit"], "헤더 %v", got)
		require.Equal(t, "11", got["retry-after"], "헤더 %v", got)
	})
	t.Run("식별자별 허용 횟수를 1로 설정하면 같은 식별자의 두 번째 로그인 제출은 429로 답한다", func(t *testing.T) {
		body := `{"method":"password","identifier":"a@example.com"}`
		resp := submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, body)
		require.NotNil(t, resp.GetRequestBody(), "첫 제출을 거절함: %v", resp)
		resp = submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, body)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "두 번째 제출 응답: %v", resp)
	})
	t.Run("identity별 허용 횟수를 1로 설정하면 같은 identity의 두 번째 설정 제출은 429로 답한다", func(t *testing.T) {
		store, _ := newTestStore()
		settings := newSettingsServer(t, &fakeWhoami{sessions: map[string]string{"st": recoverySession}}, &policy.Rules{Counter: store, Limits: limits})
		assertPassed(t, settingsSubmit(t, settings(), "POST", settingsPath, jsonType, "st", passwordChange))
		resp := settingsSubmit(t, settings(), "POST", settingsPath, jsonType, "st", passwordChange)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "두 번째 제출 응답: %v", resp)
	})
}

func assertLimitStoreUnavailable(t *testing.T, resp *extprocv3.ProcessingResponse, logged *bytes.Buffer) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	require.Equal(t, 502, int(immediate.GetStatus().GetCode()), "502로 답하지 않음: %v", resp)
	require.Equal(t, `{"detail":"Authentication service unavailable"}`, string(immediate.GetBody()))
	require.Equal(t, 1, strings.Count(logged.String(), "요청 한도 저장소를 쓸 수 없음"), "로그 %q", logged.String())
}

func TestProcessLimitStoreError(t *testing.T) {
	t.Run("저장소가 오류를 돌려주면 POST를 Kratos로 넘기지 않고 502로 답하며 로그를 한 줄 남긴다", func(t *testing.T) {
		store := &failingStore{fails: func(string) bool { return true }}
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Counter: store, Limits: policy.DefaultLimits}})
		logged := captureLog(t)
		assertLimitStoreUnavailable(t, exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true)), logged)
		require.Equal(t, 1, store.calls, "저장소 호출 횟수")
	})
	t.Run("식별자를 셀 때 저장소가 오류를 돌려주면 로그인 제출을 본문을 받은 뒤 502로 답하며 로그를 한 줄 남긴다", func(t *testing.T) {
		store := &failingStore{fails: func(key string) bool { return strings.Contains(key, " identifier ") }}
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Counter: store, Limits: policy.DefaultLimits}})
		logged := captureLog(t)
		resp := submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, `{"method":"password","identifier":"a@example.com"}`)
		assertLimitStoreUnavailable(t, resp, logged)
	})
	t.Run("저장소가 받으면 제출을 넘긴다", func(t *testing.T) {
		store := &failingStore{fails: func(string) bool { return false }}
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Counter: store, Limits: policy.DefaultLimits}})
		resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		require.NotNil(t, resp.GetRequestHeaders(), "거절함: %v", resp)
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

// newIdentifierLimitStreams는 testClientIPHeader로 클라이언트 주소를 읽고 제출을 세는 Server를 띄우고, 그 Counter의 시계를
// 돌려준다.
func newIdentifierLimitStreams(t *testing.T) (func() extprocv3.ExternalProcessor_ProcessClient, *clock) {
	t.Helper()
	l, c := newTestLimiter()
	return streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: *l, ClientIPHeader: testClientIPHeader}), c
}

// passedBody는 본문 단계에서 거절하지 않고 넘겼는지 답한다.
func passedBody(resp *extprocv3.ProcessingResponse) bool { return resp.GetRequestBody() != nil }

const memberLogin = `{"method":"password","identifier":"member@example.com","password":"x"}`

func TestProcessIdentifierLimit(t *testing.T) {
	t.Run("같은 IP의 같은 식별자 로그인은 5번까지 넘기고 6번째는 한도 5의 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for i := range 5 {
			resp := loginFrom(t, stream, "/identity/self-service/login?flow=a", "203.0.113.1", memberLogin)
			require.True(t, passedBody(resp), "%d번째를 거절함: %v", i+1, resp)
		}
		resp := loginFrom(t, stream, "/identity/self-service/login?flow=a", "203.0.113.1", memberLogin)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "6번째: %v", resp)
		require.Equal(t, "5", rateLimitLimit(resp), "6번째: %v", resp)
	})
	t.Run("경로 표기와 식별자 표기가 달라도 같은 제출 경로·식별자면 함께 센다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		bodies := []string{memberLogin, `{"method":"password","identifier":"MEMBER@example.com"}`, `{"method":"password","identifier":" member@example.com\t"}`, `{"method":"password","password_identifier":"member@example.com"}`, memberLogin}
		paths := []string{"/identity/self-service/login", "/identity/self-service/login/", "/identity/Self-Service/Login", "/identity/self-service/login?flow=b", "/identity/self-service/login"}
		for i := range 5 {
			resp := loginFrom(t, stream, paths[i], "203.0.113.1", bodies[i])
			require.True(t, passedBody(resp), "%d번째를 거절함: %v", i+1, resp)
		}
		resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "6번째: %v", resp)
	})
	t.Run("한 식별자가 한도에 닿아도 다른 식별자, 다른 IP, 다른 제출 경로는 넘긴다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin)
		}
		others := []struct{ path, ip, body string }{
			{"/identity/self-service/login", "203.0.113.1", `{"method":"password","identifier":"other@example.com"}`},
			{"/identity/self-service/login", "203.0.113.2", memberLogin},
			{"/identity/self-service/recovery", "203.0.113.1", `{"method":"code","email":"member@example.com"}`},
		}
		for _, o := range others {
			resp := loginFrom(t, stream, o.path, o.ip, o.body)
			require.True(t, passedBody(resp), "%+v를 거절함: %v", o, resp)
		}
	})
	t.Run("한도에 닿은 식별자도 60초가 지나면 다시 넘긴다", func(t *testing.T) {
		stream, c := newIdentifierLimitStreams(t)
		for range 5 {
			loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin)
		}
		c.t = c.t.Add(policy.DefaultLimits.Window)
		resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin)
		require.True(t, passedBody(resp), "거절함: %v", resp)
	})
}

func TestProcessIdentifierLimitNotCounted(t *testing.T) {
	t.Run("식별자가 없는 가입 제출은 식별자로 세지 않아 10번 넘긴다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for i := range 10 {
			resp := loginFrom(t, stream, "/identity/self-service/registration", "203.0.113.1", `{"method":"oidc","provider":"example"}`)
			require.True(t, passedBody(resp), "%d번째를 거절함: %v", i+1, resp)
		}
	})
	t.Run("ASCII 밖의 식별자로 거절한 제출은 식별자로 세지 않는다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertInvalidIdentifier(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"method":"password","identifier":"İnfo@mail.test"}`))
		}
		for i := range 5 {
			resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"method":"password","identifier":"info@mail.test"}`)
			require.True(t, passedBody(resp), "%d번째를 거절함: %v", i+1, resp)
		}
	})
	t.Run("본문의 표현으로 거절한 제출은 식별자로 세지 않는다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertUnreadableBody(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"method":"password","identifier":"info@mail.test","traits.email":"x"}`))
		}
		resp := loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"method":"password","identifier":"info@mail.test"}`)
		require.True(t, passedBody(resp), "거절함: %v", resp)
	})
	t.Run("쿼리 문자열 규칙으로 거절한 제출도 식별자로 세어 6번째는 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertUnreadableBody(t, loginFrom(t, stream, "/identity/self-service/login?flow=a&x=1", "203.0.113.1", memberLogin))
		}
		resp := loginFrom(t, stream, "/identity/self-service/login?flow=a&x=1", "203.0.113.1", memberLogin)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "6번째: %v", resp)
	})
	t.Run("IP 한도에 걸린 로그인 제출은 식별자 한도보다 먼저 한도 60의 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin))
	})
}
