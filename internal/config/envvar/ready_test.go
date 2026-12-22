package envvar_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

func TestReadyTimeout(t *testing.T) {
	t.Run("HEALTH_READY_TIMEOUT가 없으면 5초다", func(t *testing.T) {
		got, err := envvar.ReadyTimeout()
		require.NoError(t, err)
		require.Equal(t, 5*time.Second, got)
	})
	for value, want := range map[string]time.Duration{
		"": 5 * time.Second, "1ms": time.Millisecond, "2s": 2 * time.Second, "1500ms": 1500 * time.Millisecond,
		"30s": 30 * time.Second,
	} {
		t.Run("HEALTH_READY_TIMEOUT가 "+strconv.Quote(value)+"이면 "+want.String()+"다", func(t *testing.T) {
			t.Setenv(envvar.HealthReadyTimeout.Name, value)
			got, err := envvar.ReadyTimeout()
			require.NoError(t, err)
			require.Equal(t, want, got)
		})
	}
	for _, value := range []string{"5", "abc", "5 s", "0", "0s", "-1s", "30001ms", "31s", "1m"} {
		t.Run("HEALTH_READY_TIMEOUT가 "+strconv.Quote(value)+"이면 이름과 값을 적은 오류다", func(t *testing.T) {
			t.Setenv(envvar.HealthReadyTimeout.Name, value)
			_, err := envvar.ReadyTimeout()
			require.ErrorContains(t, err, "HEALTH_READY_TIMEOUT")
			require.ErrorContains(t, err, strconv.Quote(value))
		})
	}
}
