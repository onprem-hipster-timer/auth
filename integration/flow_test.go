//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestEnvoyWithPolicySettings(t *testing.T) {
	env := startPolicy(t)

	t.Run("메일 복구 세션의 설정 제출은 whoami를 거쳐 Authorization 없이 Kratos에 닿고 courier를 한 번 부른다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/settings?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Session-Token": {"recovery"}, "Authorization": {"Bearer other"},
		}, `{"method":"password","password":"New-Pass-123"}`)
		got := env.kratos.take()
		t.Logf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		if resp.status != 200 || len(got) != 2 || got[0].uri != "/sessions/whoami" || got[1].uri != "/self-service/settings?flow=a" ||
			got[1].header.Get("Authorization") != "" || got[1].header.Get("X-Session-Token") != "recovery" {
			t.Fatalf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		}
		if n := env.mail.count(); n != 1 {
			t.Fatalf("courier 호출 %d번", n)
		}
	})
}

func TestEnvoyWithPolicyAccessRecord(t *testing.T) {
	env := startPolicy(t)

	for _, flow := range []string{"identity", "big", "huge", "text", "rejected"} {
		want := map[string]string{"identity": "identity-1", "big": "identity-big"}[flow]
		name := map[bool]string{true: "접근 기록 한 줄을 " + want + "로 남긴다", false: "접근 기록을 남기지 않는다"}[want != ""]
		t.Run("Kratos가 "+flow+" 응답으로 답한 로그인 제출은 클라이언트에 같은 바이트가 가고 "+name, func(t *testing.T) {
			env.access.take()
			resp := send(t, "POST", "/identity/self-service/login?flow="+flow, http.Header{
				"Content-Type": {"application/json"}, "X-Client-Ip": {"203.0.113.77"},
			}, `{"method":"password","identifier":"`+flow+`@example.com","password":"x"}`)
			env.kratos.take()
			got := env.access.take()
			t.Logf("응답 %d, 본문 %d바이트, 기록 %q", resp.status, len(resp.body), got)
			if resp.err != nil || resp.body != loginResponses[flow] {
				t.Fatalf("응답 본문이 다름: %d, %d바이트", resp.status, len(resp.body))
			}
			if want == "" && len(got) != 0 ||
				want != "" && (len(got) != 1 || !strings.Contains(got[0], `"identity_id":"`+want+`"`) || !strings.Contains(got[0], `"ip":"203.0.113.77"`)) {
				t.Fatalf("기록: %q", got)
			}
		})
	}
}

func TestEnvoyWithPolicyCourier(t *testing.T) {
	env := startPolicy(t)

	t.Run("복구 제출의 응답은 Kratos가 답한 뒤 10초 걸리는 courier 호출이 끝나야 클라이언트에 온다", func(t *testing.T) {
		release := env.mail.hold()
		done := make(chan reply, 1)
		sent := time.Now()
		go func() {
			done <- doQuietly(t, "POST", "/identity/self-service/recovery?flow=a", "application/x-www-form-urlencoded", "method=code&email=a%40example.com")
		}()
		select {
		case <-env.mail.calls:
		case <-time.After(5 * time.Second):
			t.Fatal("courier를 부르지 않음")
		}
		calledAt := time.Since(sent)
		if got := env.kratos.take(); len(got) != 1 || got[0].uri != "/self-service/recovery?flow=a" {
			t.Fatalf("courier를 부를 때 Kratos가 받은 요청: %+v", got)
		}
		select {
		case resp := <-done:
			t.Fatalf("courier가 끝나기 전에 응답이 옴: %+v", resp)
		case <-time.After(10 * time.Second):
		}
		releasedAt := time.Since(sent)
		release()
		resp := <-done
		t.Logf("courier 호출 %s, courier 끝 %s, 응답 도착 %s: %d %s", calledAt, releasedAt, time.Since(sent), resp.status, resp.body)
		if resp.err != nil || resp.status != 200 || resp.body != `{"upstream":true}` {
			t.Fatalf("응답이 다름: %+v", resp)
		}
	})
}
