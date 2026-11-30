package policy_test

import (
	"strings"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/envvar"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func TestLimitsFromEnv(t *testing.T) {
	t.Run("변수가 없으면 DefaultLimits를 반환한다", func(t *testing.T) {
		if got, err := policy.LimitsFromEnv(); err != nil || got != policy.DefaultLimits {
			t.Fatalf("값 %+v, 오류 %v", got, err)
		}
	})
	t.Run("설정한 횟수와 집계 기간(초)을 반환한다", func(t *testing.T) {
		t.Setenv(envvar.RateLimitPerIP.Name, "100")
		t.Setenv(envvar.RateLimitPerIdentifier.Name, "3")
		t.Setenv(envvar.RateLimitPerIdentity.Name, "4")
		t.Setenv(envvar.RateLimitWindow.Name, "300")
		want := policy.Limits{PerIP: 100, PerIdentifier: 3, PerIdentity: 4, Window: 300 * time.Second}
		if got, err := policy.LimitsFromEnv(); err != nil || got != want {
			t.Fatalf("값 %+v, 오류 %v", got, err)
		}
	})
	for _, v := range []envvar.Var{envvar.RateLimitPerIP, envvar.RateLimitPerIdentifier, envvar.RateLimitPerIdentity, envvar.RateLimitWindow} {
		t.Run(v.Name+"가 0이면 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			t.Setenv(v.Name, "0")
			if _, err := policy.LimitsFromEnv(); err == nil || !strings.Contains(err.Error(), v.Name) {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}
