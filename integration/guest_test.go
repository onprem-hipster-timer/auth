//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"
)

func TestEnvoyWithPolicyGuestLogin(t *testing.T) {
	env := startPolicy(t)

	guestLogin := `{"method":"password","identifier":"g1@guest.invalid","password":"1234"}`
	t.Run("통과하는 X-Turnstile-Token을 붙인 게스트 handle 로그인은 그 토큰을 siteverify에 보낸 뒤 토큰 헤더 없이 Kratos에 닿는다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/login?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Turnstile-Token": {"accept-1"}, "X-Client-Ip": {"203.0.113.80"},
		}, guestLogin)
		got := env.kratos.take()
		tokens := env.turnstile.take()
		t.Logf("응답 %d, siteverify가 받은 토큰 %q, Kratos가 받은 요청: %+v", resp.status, tokens, got)
		if resp.status != 200 || len(tokens) != 1 || tokens[0] != "accept-1" || len(got) != 1 ||
			got[0].uri != "/self-service/login?flow=a" || got[0].header.Get("X-Turnstile-Token") != "" {
			t.Fatalf("응답 %d, siteverify %q, Kratos가 받은 요청: %+v", resp.status, tokens, got)
		}
	})
	t.Run("X-Turnstile-Token 헤더를 두 줄로 보낸 게스트 handle 로그인은 첫 줄의 토큰으로 확인한다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/login?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Turnstile-Token": {"accept-first", "accept-second"}, "X-Client-Ip": {"203.0.113.81"},
		}, guestLogin)
		env.kratos.take()
		tokens := env.turnstile.take()
		t.Logf("응답 %d, siteverify가 받은 토큰 %q", resp.status, tokens)
		if resp.status != 200 || len(tokens) != 1 || tokens[0] != "accept-first" {
			t.Fatalf("응답 %d, siteverify %q", resp.status, tokens)
		}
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
			if resp.status != 403 || resp.body != want || resp.contentType != "application/json" || len(got) != 0 {
				t.Fatalf("응답 %+v, Kratos가 받은 요청: %+v", resp, got)
			}
		})
	}
}

func TestEnvoyWithPolicyGuestAddress(t *testing.T) {
	env := startPolicy(t)

	t.Run("게스트 주소로 보낸 복구 제출은 Kratos에 닿지 않고 400 address_not_accepted로 답하며 courier를 부르지 않는다", func(t *testing.T) {
		env.mail.count()
		resp := do(t, "POST", "/identity/self-service/recovery?flow=a", "application/x-www-form-urlencoded", "method=code&email=+X%40Guest.Invalid+")
		got := env.kratos.take()
		want := `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request","reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`
		if resp.status != 400 || resp.body != want || len(got) != 0 || env.mail.count() != 0 {
			t.Fatalf("응답 %+v, Kratos가 받은 요청: %+v", resp, got)
		}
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
		if resp.status != 200 || took < 19*time.Second || len(tokens) != 1 || len(got) != 2 || got[0].uri != "/sessions/whoami" ||
			got[1].uri != "/self-service/settings?flow=a" || got[1].header.Get("X-Turnstile-Token") != "" {
			t.Fatalf("응답 %d, %s 걸림, siteverify %q, Kratos가 받은 요청: %+v", resp.status, took, tokens, got)
		}
		env.mail.count()
	})
}
