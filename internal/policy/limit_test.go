package policy_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func TestLimitsFromEnv(t *testing.T) {
	t.Run("변수가 없으면 DefaultLimits를 반환한다", func(t *testing.T) {
		got, err := policy.LimitsFromEnv()
		require.NoError(t, err)
		require.Equal(t, policy.DefaultLimits, got)
	})
	t.Run("설정한 횟수와 집계 기간(초)을 반환한다", func(t *testing.T) {
		t.Setenv(envvar.RateLimitPerIP.Name, "100")
		t.Setenv(envvar.RateLimitPerIdentifier.Name, "3")
		t.Setenv(envvar.RateLimitPerIdentity.Name, "4")
		t.Setenv(envvar.RateLimitWindow.Name, "300")
		want := policy.Limits{PerIP: 100, PerIdentifier: 3, PerIdentity: 4, Window: 300 * time.Second}
		got, err := policy.LimitsFromEnv()
		require.NoError(t, err)
		require.Equal(t, want, got)
	})
	for _, v := range []envvar.Var{envvar.RateLimitPerIP, envvar.RateLimitPerIdentifier, envvar.RateLimitPerIdentity, envvar.RateLimitWindow} {
		t.Run(v.Name+"가 0이면 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			t.Setenv(v.Name, "0")
			_, err := policy.LimitsFromEnv()
			require.Error(t, err)
			require.Contains(t, err.Error(), v.Name)
		})
	}
}
