//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// hydraAdmin은 Hydra 관리 API의 주소다.
var hydraAdmin = "http://127.0.0.1:" + strconv.Itoa(layout.HydraAdminPort)

// hydraAdminStatus는 Hydra 관리 API에 본문 없이 보낸 요청의 응답 상태다.
func hydraAdminStatus(t *testing.T, method, path string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, hydraAdmin+path, http.NoBody)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

// TestEnvoyWithHookTokenTTL은 ACCESS_TOKEN_TTL을 짧게 바꾼 실행에서 hook-client가 첫 훅 요청에야 훅 클라이언트를 등록하고,
// 받은 토큰을 갱신 시점까지 다시 쓰다가 새 토큰으로 바꾸며, Hydra에서 지운 클라이언트를 다시 등록하는지 확인한다
// (compose.features.yaml의 test-features-ory-hook-token).
func TestEnvoyWithHookTokenTTL(t *testing.T) {
	ttl, err := time.ParseDuration(envvar.Var{Name: "ACCESS_TOKEN_TTL"}.Value())
	require.NoError(t, err, "ACCESS_TOKEN_TTL")
	require.Less(t, ttl, time.Minute, "짧은 ACCESS_TOKEN_TTL로 실행한다")
	renewAfter := ttl - min(layout.HookTokenRenewBefore, ttl/2)
	clientPath := "/admin/clients/" + envvar.KratosHookClientID.Value()
	// 앞선 실행이 등록한 클라이언트가 있으면 지운다
	hydraAdminStatus(t, "DELETE", clientPath)
	startKratosPolicy(t)
	hooks := startHooks(t)

	t.Run("훅 요청이 오기 전에는 Envoy가 hook-client를 검사해도 훅 클라이언트를 Hydra에 등록하지 않는다", func(t *testing.T) {
		waitForHealth(t, http.StatusOK, 30*time.Second)
		time.Sleep(layout.HealthCheckInterval*layout.HealthCheckHealthyAt + time.Second)
		require.Equal(t, http.StatusNotFound, hydraAdminStatus(t, "GET", clientPath))
	})

	handle := uniqueHandle("hookttl")
	newGuestIdentity(t, handle, "민수")
	token := guestLogin(t, handle)
	t.Run("첫 훅 요청에서 훅 클라이언트를 등록하고 받은 토큰을 Authorization에 넣는다", func(t *testing.T) {
		got := hooks.take()
		require.NotEmpty(t, got, "로그인 훅 요청")
		for _, call := range got {
			requireHookToken(t, call)
		}
		require.Equal(t, http.StatusOK, hydraAdminStatus(t, "GET", clientPath))
	})

	t.Run("훅 토큰의 만료 시각은 ACCESS_TOKEN_TTL로 정한다", func(t *testing.T) {
		requireHookTokenLifetime(t, ttl)
	})

	t.Run("갱신 시점 전에는 같은 토큰을 다시 쓰고, 갱신 시점이 지나면 새 토큰으로 바꾸며 그 사이 훅 요청은 모두 성공한다", func(t *testing.T) {
		testHookTokenRenewal(t, hooks, token, handle, 3*ttl, renewAfter)
	})

	t.Run("Hydra에서 훅 클라이언트를 지우면 다음 토큰 요청에서 다시 등록하고 게스트 요청이 성공한다", func(t *testing.T) {
		require.Equal(t, http.StatusNoContent, hydraAdminStatus(t, "DELETE", clientPath))
		// 받아 둔 토큰의 갱신 시점이 지나 다음 훅 요청이 토큰을 요청하게 한다
		time.Sleep(renewAfter + 500*time.Millisecond)
		resp := rename(t, token, handle, "다시 등록")
		got := hooks.take()
		require.Equal(t, 200, resp.status, "설정 응답 %s", resp.body)
		require.Len(t, got, 1)
		requireHookToken(t, got[0])
		require.Equal(t, http.StatusOK, hydraAdminStatus(t, "GET", clientPath))
	})
}

// testHookTokenRenewal은 duration 동안 0.5초마다 게스트 token으로 이름을 바꿔 모든 훅 요청이 성공하는지, 토큰이 세 번 이상
// 바뀌는지, 처음과 마지막 토큰(이 동안 받거나 다 쓰지 않았을 수 있다) 밖의 토큰을 두 번 이상 썼고 처음 쓴 때부터
// renewAfter(와 1초 여유) 안에만 썼는지 확인한다.
func testHookTokenRenewal(t *testing.T, hooks *hookServer, token, handle string, duration, renewAfter time.Duration) {
	t.Helper()
	var order []string
	uses := map[string][]time.Time{}
	for end, i := time.Now().Add(duration), 0; time.Now().Before(end); i++ {
		resp := rename(t, token, handle, "갱신 "+strconv.Itoa(i))
		got := hooks.take()
		require.Equal(t, 200, resp.status, "설정 응답 %s", resp.body)
		require.Len(t, got, 1)
		jti := requireHookToken(t, got[0]).Jti
		if _, ok := uses[jti]; !ok {
			order = append(order, jti)
		}
		uses[jti] = append(uses[jti], got[0].at)
		time.Sleep(500 * time.Millisecond)
	}
	t.Logf("%v 동안 쓰인 토큰 %d개", duration, len(order))
	require.GreaterOrEqual(t, len(order), 3)
	for _, jti := range order[1 : len(order)-1] {
		t.Logf("토큰 %s: %d번, %v 동안", jti, len(uses[jti]), uses[jti][len(uses[jti])-1].Sub(uses[jti][0]))
		at := uses[jti]
		require.GreaterOrEqual(t, len(at), 2, "토큰 %s를 쓴 횟수", jti)
		require.LessOrEqual(t, at[len(at)-1].Sub(at[0]), renewAfter+time.Second, "토큰 %s를 쓴 기간", jti)
	}
}
