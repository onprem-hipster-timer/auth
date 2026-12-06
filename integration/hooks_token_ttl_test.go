//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// hydraAdmin은 Hydra 관리 API의 주소다.
var hydraAdmin = "http://127.0.0.1:" + strconv.Itoa(layout.HydraAdminPort)

// hydraAdminDo는 Hydra 관리 API에 body를 보내고 응답 상태를 돌려준다.
func hydraAdminDo(t *testing.T, method, path, body string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, hydraAdmin+path, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

// renameUntil은 pred가 참인 응답이 나올 때까지 0.5초마다 이름 변경을 제출하고, 마지막 응답과 걸린 시간을 돌려준다.
func renameUntil(t *testing.T, token, handle string, limit time.Duration, pred func(reply) bool) (reply, time.Duration) {
	t.Helper()
	start := time.Now()
	for i := 0; time.Since(start) < limit; i++ {
		resp := rename(t, token, handle, "이름 "+strconv.Itoa(i))
		if pred(resp) {
			return resp, time.Since(start)
		}
		time.Sleep(500 * time.Millisecond)
	}
	require.Failf(t, "기다린 응답이 나오지 않음", "%v", limit)
	return reply{}, 0
}

// TestEnvoyWithHookTokenTTL은 ACCESS_TOKEN_TTL을 짧게 바꾼 실행에서 훅 요청 토큰이 만료되기 전에 바뀌는지, Hydra가 토큰을 주지
// 않을 때와 다시 줄 때 게스트 요청이 어떻게 되는지 확인한다(compose.features.yaml의 test-features-ory-hook-token).
func TestEnvoyWithHookTokenTTL(t *testing.T) {
	ttl, err := time.ParseDuration(envvar.Var{Name: "ACCESS_TOKEN_TTL"}.Value())
	require.NoError(t, err, "ACCESS_TOKEN_TTL")
	require.Less(t, ttl, time.Minute, "짧은 ACCESS_TOKEN_TTL로 실행한다")
	startKratosPolicy(t)
	hooks := startHooks(t)
	handle := uniqueHandle("hookttl")
	newGuestIdentity(t, handle, "민수")
	token := guestLogin(t, handle)
	hooks.take()

	t.Run("훅 토큰의 만료 시각은 ACCESS_TOKEN_TTL로 정한다", func(t *testing.T) {
		requireHookTokenLifetime(t, ttl)
	})

	t.Run("토큰이 만료되기 전에 새 토큰으로 바뀌고 그 사이 훅 요청은 모두 성공한다", func(t *testing.T) {
		seen := map[string]hookTokenClaims{}
		for end, i := time.Now().Add(3*ttl), 0; time.Now().Before(end); i++ {
			resp := rename(t, token, handle, "갱신 "+strconv.Itoa(i))
			got := hooks.take()
			require.Equal(t, 200, resp.status, "설정 응답 %s", resp.body)
			require.Len(t, got, 1)
			c := requireHookToken(t, got[0])
			seen[c.Jti] = c
			time.Sleep(500 * time.Millisecond)
		}
		t.Logf("%v 동안 쓰인 토큰 %d개", 3*ttl, len(seen))
		require.GreaterOrEqual(t, len(seen), 3)
	})

	t.Run("Hydra가 훅 클라이언트에 토큰을 주지 않으면 받아 둔 토큰이 만료된 뒤 게스트 요청은 400(error.code 500)으로 거부된다", func(t *testing.T) {
		require.Equal(t, http.StatusNoContent, hydraAdminDo(t, "DELETE", "/admin/clients/"+envvar.KratosHookClientID.Value(), ""))
		resp, took := renameUntil(t, token, handle, ttl+5*time.Second, func(r reply) bool { return r.status != 200 })
		t.Logf("클라이언트를 지운 뒤 %v에 응답 %d %s", took, resp.status, resp.body)
		require.Equal(t, 400, resp.status)
		require.Contains(t, resp.body, `"code":500`)
	})

	t.Run("같은 클라이언트를 다시 등록하면 Envoy를 다시 시작하지 않아도 게스트 요청이 성공한다", func(t *testing.T) {
		data, err := os.ReadFile(layout.HookClientDir + "/" + layout.HookClientFile)
		require.NoError(t, err)
		var clients []json.RawMessage
		require.NoError(t, json.Unmarshal(data, &clients))
		require.Len(t, clients, 1)
		require.Equal(t, http.StatusCreated, hydraAdminDo(t, "POST", "/admin/clients", string(clients[0])))
		resp, took := renameUntil(t, token, handle, 10*time.Second, func(r reply) bool { return r.status == 200 })
		t.Logf("다시 등록한 뒤 %v에 응답 %d", took, resp.status)
		require.Less(t, took, layout.HookTokenRetryInterval+2*time.Second)
	})
}
