//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// requireReadyLimited는 layout.ReadyPath의 요청 제한이 모두 채워질 때까지 기다린 뒤, 요청마다 연결과 클라이언트 주소를 달리해 그
// 경로에 20번 동시에 요청하고 200으로 답한 수를 반환한다. 그 수가 layout.ReadyLimitBurst이고(보내는 동안 다시 채워진 만큼은 더 받을 수
// 있다) 나머지는 모두 요청 제한 응답인지 확인한다.
func requireReadyLimited(t *testing.T) int {
	t.Helper()
	time.Sleep(layout.ReadyLimitBurst * layout.ReadyLimitInterval)
	replies := make([]reply, 20)
	start := time.Now()
	var wg sync.WaitGroup
	for i := range replies {
		wg.Go(func() {
			replies[i] = send(t, "GET", layout.ReadyPath, http.Header{"X-Forwarded-For": {"203.0.113." + strconv.Itoa(100+i)}}, "")
		})
	}
	wg.Wait()
	refilled := int(time.Since(start) / layout.ReadyLimitInterval)
	passed := 0
	for _, resp := range replies {
		require.NoError(t, resp.err)
		if resp.status == 200 {
			passed++
			continue
		}
		require.Equal(t, 429, resp.status, "응답 %+v", resp)
		requireRateLimited(t, resp)
		require.Equal(t, "1", resp.header.Get("Retry-After"))
	}
	require.GreaterOrEqual(t, passed, layout.ReadyLimitBurst, "200으로 답한 요청")
	require.LessOrEqual(t, passed, layout.ReadyLimitBurst+refilled, "200으로 답한 요청")
	return passed
}

func TestEnvoyWithPolicyReadyLimit(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)

	t.Run("여러 주소에서 /health/ready를 동시에 20번 요청하면 5번은 200, 나머지는 429이고 Kratos와 Hydra는 200으로 답한 요청만 받는다", func(t *testing.T) {
		env.kratos.take()
		env.hydra.take()
		passed := requireReadyLimited(t)
		require.Len(t, env.kratos.take(), passed, "Kratos가 받은 요청")
		require.Len(t, env.hydra.take(), passed, "Hydra가 받은 요청")
	})
	t.Run("/health/ready가 429로 답하는 동안에도 /health/alive와 Kratos, Hydra로 가는 요청은 200이다", func(t *testing.T) {
		requireReadyLimited(t)
		for _, path := range []string{layout.AlivePath, "/identity/sessions/whoami", "/.well-known/jwks.json"} {
			require.Equal(t, 200, do(t, "GET", path, "", "").status, path)
		}
	})
	t.Run("/health/ready가 429로 답한 뒤 1초를 기다려 다시 요청하면 200이다", func(t *testing.T) {
		requireReadyLimited(t)
		require.Equal(t, 200, doReady(t, layout.ReadyPath).status)
	})
}
