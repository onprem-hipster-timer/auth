package policy

import (
	"os"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/envvar"
)

// clearServerEnv는 policy 서비스 환경 변수를 모두 제거한다(테스트가 끝나면 되돌린다).
func clearServerEnv(t *testing.T) {
	t.Helper()
	for _, v := range envvar.Policy {
		t.Setenv(v.Name, "")
		if err := os.Unsetenv(v.Name); err != nil {
			t.Fatal(err)
		}
	}
}

func TestServerFromEnv(t *testing.T) {
	t.Run("변수가 없으면 요청 제한은 DefaultLimits로 켜고 게스트 규칙은 끈다", func(t *testing.T) {
		clearServerEnv(t)
		s, err := ServerFromEnv()
		if err != nil {
			t.Fatal(err)
		}
		if s.Limiter == nil || s.Limiter.limits != DefaultLimits || s.Guest != nil || s.Courier == nil {
			t.Fatalf("설정 %+v", s)
		}
	})
	t.Run("RATE_LIMIT_ENABLED=false면 요청 제한 횟수를 읽지 않는다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.RateLimitEnabled.Name, "false")
		t.Setenv(envvar.RateLimitPerIP.Name, "abc")
		if s, err := ServerFromEnv(); err != nil || s.Limiter != nil {
			t.Fatalf("설정 %+v, 오류 %v", s, err)
		}
	})
	t.Run("GUEST_ENABLED=true와 TURNSTILE_SECRET_KEY를 설정하면 게스트 규칙을 켠다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.GuestEnabled.Name, "true")
		t.Setenv(envvar.TurnstileSecretKey.Name, "key")
		if s, err := ServerFromEnv(); err != nil || s.Guest == nil || s.Guest.SchemaID != "guest" {
			t.Fatalf("설정 %+v, 오류 %v", s, err)
		}
	})
}
