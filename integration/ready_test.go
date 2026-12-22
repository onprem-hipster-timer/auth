//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// databaseDown은 기록용 서버가 layout.ReadyPath에 503과 함께 보내는 본문이다.
const databaseDown = `{"errors":{"database":"down"}}`

// unready는 layout.ReadyPath에 503과 databaseDown으로 답한다.
var unready = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(databaseDown))
})

// silent는 요청한 쪽이 연결을 끊을 때까지 답하지 않는다.
var silent = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })

// answerReady는 t가 끝날 때까지 u가 layout.ReadyPath에 h로 답하게 한다.
func answerReady(t *testing.T, u *upstream, h http.HandlerFunc) {
	t.Helper()
	u.ready.Store(&h)
	t.Cleanup(func() { u.ready.Store(nil) })
}

// waitReadyToken은 layout.ReadyPath 요청 한 번이 요청 제한에 걸리지 않게 기다린다. 제한은 통합 테스트 실행 내내 모든 테스트의
// 요청을 합해 세고 layout.ReadyLimitInterval마다 한 번씩 채우므로, 앞선 요청 수와 상관없이 그만큼 기다리면 한 번은 받는다.
func waitReadyToken() { time.Sleep(layout.ReadyLimitInterval) }

// doReady는 waitReadyToken 뒤에 GET path 요청을 보낸다.
func doReady(t *testing.T, path string) reply {
	t.Helper()
	waitReadyToken()
	return do(t, "GET", path, "", "")
}

func TestEnvoyWithPolicyReady(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)
	env.kratos.take()
	env.hydra.take()

	t.Run("모두 준비됐으면 /health/ready는 policy 서비스를 거치지 않고 Kratos와 Hydra에 한 번씩 물어 Hydra의 200으로 답한다", func(t *testing.T) {
		before := env.processStreams.Load()
		waitReadyToken()
		resp := send(t, "GET", layout.ReadyPath, http.Header{"Authorization": {"Bearer t"}}, "")
		require.NoError(t, resp.err)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"upstream":true}`, resp.body)
		kratos, hydra := env.kratos.take(), env.hydra.take()
		require.Len(t, kratos, 1, "Kratos가 받은 요청")
		require.Equal(t, "GET", kratos[0].method)
		require.Empty(t, kratos[0].header.Values("Authorization"), "Kratos가 받은 Authorization")
		require.Len(t, hydra, 1, "Hydra가 받은 요청")
		require.Equal(t, before, env.processStreams.Load(), "policy 서비스가 받은 ext_proc 스트림 수")
	})
	t.Run("Kratos가 503으로 답하면 /health/ready는 Hydra에 묻지 않고 503이고 /health/alive는 200이다", func(t *testing.T) {
		answerReady(t, env.kratos, unready)
		for _, path := range []string{layout.ReadyPath, layout.ReadyPath + "?x=1"} {
			resp := doReady(t, path)
			require.Equal(t, 503, resp.status, "%s 응답 %+v", path, resp)
			requireUnavailable(t, resp)
		}
		require.Empty(t, env.hydra.take(), "Hydra가 받은 요청")
		requireStaysAlive(t)
	})
	t.Run("Hydra가 503으로 답하면 /health/ready는 Hydra의 503과 본문이고 /health/alive는 200이다", func(t *testing.T) {
		answerReady(t, env.hydra, unready)
		resp := doReady(t, layout.ReadyPath)
		require.Equal(t, 503, resp.status, "응답 %+v", resp)
		require.Equal(t, databaseDown, resp.body)
		requireStaysAlive(t)
	})
	t.Run("Kratos와 Hydra가 다시 200으로 답하면 재시작 없이 다음 /health/ready가 200이다", func(t *testing.T) {
		require.Equal(t, 200, doReady(t, layout.ReadyPath).status)
	})
	t.Run("/health/ready 요청이 없는 동안 Kratos와 Hydra는 준비 상태를 묻는 요청을 받지 않는다", func(t *testing.T) {
		env.kratos.take()
		env.hydra.take()
		time.Sleep(layout.HealthCheckInterval*2 + time.Second)
		require.Empty(t, env.kratos.take(), "Kratos가 받은 요청")
		require.Empty(t, env.hydra.take(), "Hydra가 받은 요청")
	})
}

func TestEnvoyWithPolicyReadyFailures(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)
	env.hydra.take()
	parent := t

	t.Run("Kratos가 제한 시간 안에 답하지 않으면 /health/ready는 Hydra에 묻지 않고 503이다", func(t *testing.T) {
		answerReady(t, env.kratos, silent)
		requireReadyTimeout(t, 503)
		require.Empty(t, env.hydra.take(), "Hydra가 받은 요청")
	})
	t.Run("Hydra가 제한 시간 안에 답하지 않으면 /health/ready는 504다", func(t *testing.T) {
		answerReady(t, env.hydra, silent)
		requireReadyTimeout(t, 504)
	})
	t.Run("Kratos가 멈추면 /health/ready는 Hydra에 묻지 않고 503이고, 다시 띄우면 200이다", func(t *testing.T) {
		env.hydra.take()
		require.NoError(t, env.kratosServer.Close())
		resp := doReady(t, layout.ReadyPath)
		require.Equal(t, 503, resp.status, "응답 %+v", resp)
		requireUnavailable(t, resp)
		require.Empty(t, env.hydra.take(), "Hydra가 받은 요청")
		env.kratosServer = serve(parent, layout.KratosPort, env.kratos)
		waitForHealth(t, 200, healthUpWithin)
		require.Equal(t, 200, doReady(t, layout.ReadyPath).status)
	})
	t.Run("Hydra가 멈추면 /health/ready는 503이고, 다시 띄우면 200이다", func(t *testing.T) {
		require.NoError(t, env.hydraServer.Close())
		resp := doReady(t, layout.ReadyPath)
		require.Equal(t, 503, resp.status, "응답 %+v", resp)
		requireUnavailable(t, resp)
		env.hydraServer = serve(parent, layout.HydraPort, env.hydra)
		waitForHealth(t, 200, healthUpWithin)
		require.Equal(t, 200, doReady(t, layout.ReadyPath).status)
	})
}

// requireReadyNeedsAlive는 stop 뒤 layout.AlivePath가 503이면 layout.ReadyPath도 Kratos와 Hydra에 묻지 않고 503이고, restart 뒤
// layout.AlivePath가 200이면 layout.ReadyPath도 200인지 확인한다.
func requireReadyNeedsAlive(t *testing.T, env *policyEnv, stop, restart func()) {
	t.Helper()
	stop()
	waitForHealth(t, 503, healthDownWithin)
	env.kratos.take()
	env.hydra.take()
	resp := doReady(t, layout.ReadyPath)
	assert.Equal(t, 503, resp.status, "응답 %+v", resp)
	assert.Equal(t, unavailable, resp.body)
	assert.Equal(t, "application/json", resp.contentType)
	assert.Empty(t, env.kratos.take(), "Kratos가 받은 요청")
	assert.Empty(t, env.hydra.take(), "Hydra가 받은 요청")
	restart()
	waitForHealth(t, 200, healthUpWithin)
	require.Equal(t, 200, doReady(t, layout.ReadyPath).status)
}

func TestEnvoyWithPolicyReadyNeedsAlive(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)
	// 다시 띄운 서버는 하위 테스트가 아니라 이 테스트가 끝날 때 닫는다
	parent := t
	for _, c := range []struct {
		name          string
		stop, restart func()
	}{
		{"policy 서비스가 멈추면", func() { env.policyServer.Stop() }, func() { env.servePolicy(parent) }},
		{
			"인가 서비스가 멈추면", func() { _ = env.consentServer.Close() },
			func() { env.consentServer = serve(parent, layout.ConsentPort, env.consent) },
		},
		{
			"Kratos가 상태 검사에만 503으로 답하면",
			func() { env.kratos.unhealthy.Store(true) }, func() { env.kratos.unhealthy.Store(false) },
		},
		{
			"Hydra가 상태 검사에만 503으로 답하면",
			func() { env.hydra.unhealthy.Store(true) }, func() { env.hydra.unhealthy.Store(false) },
		},
	} {
		t.Run(c.name+" /health/ready는 Kratos와 Hydra에 묻지 않고 503이고, 다시 정상이 되면 200이다", func(t *testing.T) {
			requireReadyNeedsAlive(t, env, c.stop, c.restart)
		})
	}
}

// requireStaysAlive는 Envoy의 상태 검사가 한 번 이상 지나간 뒤 layout.AlivePath가 200인지 확인한다.
func requireStaysAlive(t *testing.T) {
	t.Helper()
	time.Sleep(layout.HealthCheckInterval + time.Second)
	require.Equal(t, 200, do(t, "GET", layout.AlivePath, "", "").status)
}

// requireReadyTimeout은 layout.ReadyPath가 제한 시간(HEALTH_READY_TIMEOUT의 기본값)이 지난 뒤 status로 답하는지 확인한다.
func requireReadyTimeout(t *testing.T, status int) {
	t.Helper()
	waitReadyToken()
	start := time.Now()
	resp := do(t, "GET", layout.ReadyPath, "", "")
	took := time.Since(start)
	require.Equal(t, status, resp.status, "응답 %+v", resp)
	requireUnavailable(t, resp)
	require.InDelta(t, layout.DefaultReadyTimeout.Seconds(), took.Seconds(), 1, "걸린 시간(초)")
}

func TestEnvoyWithFeaturesPolicyReady(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)

	t.Run("ORIGIN_HEADER_NAME 헤더 없는 /health/ready도 policy 서비스를 거치지 않고 200이다", func(t *testing.T) {
		before := env.processStreams.Load()
		waitReadyToken()
		resp := sendRaw(t, "GET", layout.ReadyPath, http.Header{}, "")
		require.NoError(t, resp.err, "응답 %+v", resp)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, before, env.processStreams.Load(), "policy 서비스가 받은 ext_proc 스트림 수")
	})
	parent := t
	t.Run("hook-client가 멈추면 /health/ready는 Kratos와 Hydra에 묻지 않고 503이고, 다시 띄우면 200이다", func(t *testing.T) {
		requireReadyNeedsAlive(t, env, env.hookClient.Stop, func() { startHookClient(parent) })
	})
	t.Run("Smokescreen이 멈추면 /health/ready는 Kratos와 Hydra에 묻지 않고 503이고, 다시 띄우면 200이다", func(t *testing.T) {
		requireReadyNeedsAlive(t, env, func() { stopSmokescreen(t) }, func() { startSmokescreen(t) })
	})
}

func TestEnvoyWithHydraReady(t *testing.T) {
	startConsent(t)
	startHydraPolicy(t)
	waitForHealth(t, 200, 30*time.Second)
	resp := doReady(t, layout.ReadyPath)
	require.Equal(t, 200, resp.status, "실제 Kratos, Hydra로 확인한 /health/ready 응답 %+v", resp)
	require.JSONEq(t, `{"status":"ok"}`, resp.body)
}
