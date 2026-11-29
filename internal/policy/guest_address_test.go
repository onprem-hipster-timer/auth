package policy

import (
	"testing"
)

func TestProcessGuestAddress(t *testing.T) {
	for _, path := range []string{"/identity/self-service/verification?flow=a", "/identity/self-service/recovery?flow=a"} {
		t.Run(path+"에 게스트 주소를 보내면 Kratos로 전달한다", func(t *testing.T) {
			assertForwarded(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, jsonType, `{"method":"code","email":"x@guest.invalid"}`))
		})
	}
	t.Run("게스트 주소의 복구 제출도 식별자별로 집계해 6번째는 허용 횟수 5의 429로 응답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		for range 5 {
			assertForwarded(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"x@guest.invalid"}`))
		}
		resp := loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":" X@guest.invalid"}`)
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || header(headerMapOf(resp), "x-ratelimit-limit") != "5" {
			t.Fatalf("6번째 응답: %v", resp)
		}
	})
}
