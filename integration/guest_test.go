//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithPolicyGuestLogin(t *testing.T) {
	env := startPolicy(t)

	guestLogin := `{"method":"password","identifier":"g1@guest.invalid","password":"1234"}`
	t.Run("통과하는 X-Turnstile-Token을 붙인 게스트 handle 로그인은 그 토큰을 siteverify에 보낸 뒤 X-Turnstile-Token 없이 Kratos로 전달된다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/login?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Turnstile-Token": {"accept-1"}, "X-Client-Ip": {"203.0.113.80"},
		}, guestLogin)
		got := env.kratos.take()
		tokens := env.turnstile.take()
		t.Logf("응답 %d, siteverify가 받은 토큰 %q, Kratos가 받은 요청: %+v", resp.status, tokens, got)
		require.Equal(t, 200, resp.status, "siteverify %q, Kratos가 받은 요청: %+v", tokens, got)
		require.Len(t, tokens, 1, "siteverify가 받은 토큰")
		require.Equal(t, "accept-1", tokens[0])
		require.Len(t, got, 1, "Kratos가 받은 요청")
		require.Equal(t, "/self-service/login?flow=a", got[0].uri, "Kratos가 받은 요청: %+v", got)
		require.Nil(t, got[0].header.Values("X-Turnstile-Token"), "Kratos가 받은 요청: %+v", got)
	})
	t.Run("X-Turnstile-Token 헤더를 두 줄로 보낸 게스트 handle 로그인은 첫 줄의 토큰으로 확인한다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/login?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Turnstile-Token": {"accept-first", "accept-second"}, "X-Client-Ip": {"203.0.113.81"},
		}, guestLogin)
		env.kratos.take()
		tokens := env.turnstile.take()
		t.Logf("응답 %d, siteverify가 받은 토큰 %q", resp.status, tokens)
		require.Equal(t, 200, resp.status, "siteverify %q", tokens)
		require.Len(t, tokens, 1, "siteverify가 받은 토큰")
		require.Equal(t, "accept-first", tokens[0])
	})
	for _, c := range []struct {
		name  string
		token []string
	}{{"토큰 없이 보낸", nil}, {"통과하지 못하는 토큰을 붙인", []string{"reject-1"}}} {
		t.Run(c.name+" 게스트 handle 로그인은 Kratos에 닿지 않고 403 guest_verification_failed로 답한다", func(t *testing.T) {
			header := http.Header{"Content-Type": {"application/json"}, "X-Client-Ip": {"203.0.113.82"}}
			if c.token != nil {
				header["X-Turnstile-Token"] = c.token
			}
			resp := send(t, "POST", "/identity/self-service/login?flow=a", header, guestLogin)
			got := env.kratos.take()
			env.turnstile.take()
			want := `{"error":{"id":"guest_verification_failed","code":403,"status":"Forbidden","reason":"확인을 통과하지 못했습니다. 다시 시도하세요."}}`
			require.Equal(t, 403, resp.status, "응답 %+v, Kratos가 받은 요청: %+v", resp, got)
			require.Equal(t, want, resp.body)
			require.Equal(t, "application/json", resp.contentType)
			require.Empty(t, got, "Kratos가 받은 요청")
		})
	}
}

func TestEnvoyWithPolicyGuestAddress(t *testing.T) {
	env := startPolicy(t)

	t.Run("게스트 주소로 보낸 복구 제출은 Kratos로 전달하지 않고 400 address_not_accepted로 응답하며 courier를 호출하지 않는다", func(t *testing.T) {
		env.mail.count()
		resp := do(t, "POST", "/identity/self-service/recovery?flow=a", "application/x-www-form-urlencoded", "method=code&email=+X%40Guest.Invalid+")
		got := env.kratos.take()
		want := `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request","reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`
		require.Equal(t, 400, resp.status, "응답 %+v, Kratos가 받은 요청: %+v", resp, got)
		require.Equal(t, want, resp.body)
		require.Empty(t, got, "Kratos가 받은 요청")
		require.Zero(t, env.mail.count(), "courier 호출 수")
	})
}

func TestEnvoyWithPolicyGuestSettings(t *testing.T) {
	env := startPolicy(t)

	t.Run("whoami에 14.5초, siteverify에 4.7초 걸리는 게스트 세션의 profile 제출도 끊기지 않고 Kratos에 닿는다", func(t *testing.T) {
		sent := time.Now()
		resp := send(t, "POST", "/identity/self-service/settings?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Session-Token": {"guest-slow"}, "X-Turnstile-Token": {"slow-1"},
		}, `{"method":"profile","traits":{"handle":"g1@guest.invalid","name":"철수"}}`)
		took := time.Since(sent)
		got := env.kratos.take()
		tokens := env.turnstile.take()
		t.Logf("응답 %d %s, %s 걸림, siteverify %q, Kratos가 받은 요청: %+v", resp.status, resp.body, took, tokens, got)
		require.Equal(t, 200, resp.status, "%s 걸림, siteverify %q, Kratos가 받은 요청: %+v", took, tokens, got)
		require.GreaterOrEqual(t, took, 19*time.Second, "응답 %d, siteverify %q, Kratos가 받은 요청: %+v", resp.status, tokens, got)
		require.Len(t, tokens, 1, "siteverify가 받은 토큰")
		require.Len(t, got, 2, "Kratos가 받은 요청")
		require.Equal(t, "/sessions/whoami", got[0].uri, "Kratos가 받은 요청: %+v", got)
		require.Equal(t, "/self-service/settings?flow=a", got[1].uri, "Kratos가 받은 요청: %+v", got)
		env.mail.count()
	})
}
