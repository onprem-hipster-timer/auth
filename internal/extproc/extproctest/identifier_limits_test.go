package extproctest

import (
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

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
