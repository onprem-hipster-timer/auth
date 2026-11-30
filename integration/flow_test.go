//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithPolicySettings(t *testing.T) {
	env := startPolicy(t)

	t.Run("메일 복구 세션의 설정 제출은 whoami를 거쳐 Authorization 없이 Kratos에 닿고 courier를 한 번 부른다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/settings?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Session-Token": {"recovery"}, "Authorization": {"Bearer other"},
		}, `{"method":"password","password":"New-Pass-123"}`)
		got := env.kratos.take()
		t.Logf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		require.Equal(t, 200, resp.status, "Kratos가 받은 요청: %+v", got)
		require.Len(t, got, 2, "Kratos가 받은 요청")
		require.Equal(t, "/sessions/whoami", got[0].uri, "Kratos가 받은 요청: %+v", got)
		require.Equal(t, "/self-service/settings?flow=a", got[1].uri, "Kratos가 받은 요청: %+v", got)
		require.Empty(t, got[1].header.Get("Authorization"), "Kratos가 받은 요청: %+v", got)
		require.Equal(t, "recovery", got[1].header.Get("X-Session-Token"), "Kratos가 받은 요청: %+v", got)
		require.Equal(t, 1, env.mail.count(), "courier 호출 수")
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
			require.NoError(t, resp.err, "응답 본문이 다름: %d, %d바이트", resp.status, len(resp.body))
			require.Equal(t, loginResponses[flow], resp.body, "응답 본문이 다름: %d, %d바이트", resp.status, len(resp.body))
			if want == "" {
				require.Empty(t, got, "기록")
			} else {
				require.Len(t, got, 1, "기록")
				require.Contains(t, got[0], `"identity_id":"`+want+`"`, "기록: %q", got)
				require.Contains(t, got[0], `"ip":"203.0.113.77"`, "기록: %q", got)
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
			require.Fail(t, "courier를 부르지 않음")
		}
		calledAt := time.Since(sent)
		got := env.kratos.take()
		require.Len(t, got, 1, "courier를 부를 때 Kratos가 받은 요청")
		require.Equal(t, "/self-service/recovery?flow=a", got[0].uri, "courier를 부를 때 Kratos가 받은 요청: %+v", got)
		select {
		case resp := <-done:
			require.Fail(t, "courier가 끝나기 전에 응답이 옴", "%+v", resp)
		case <-time.After(10 * time.Second):
		}
		releasedAt := time.Since(sent)
		release()
		resp := <-done
		t.Logf("courier 호출 %s, courier 끝 %s, 응답 도착 %s: %d %s", calledAt, releasedAt, time.Since(sent), resp.status, resp.body)
		require.NoError(t, resp.err, "응답이 다름: %+v", resp)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"upstream":true}`, resp.body)
	})
}
