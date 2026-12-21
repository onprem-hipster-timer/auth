//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// notReady는 인가 서비스가 준비되지 않았다고 답한 대상에 적는 이유다.
const notReady = "준비되지 않았습니다."

// readyChecks는 env의 기록용 Kratos, Hydra가 인가 서비스에게서 받은 준비 확인 수다.
func readyChecks(env *policyEnv) [2]int64 {
	return [2]int64{env.kratos.readyChecks.Load(), env.hydra.readyChecks.Load()}
}

func TestEnvoyWithPolicyReady(t *testing.T) {
	env := startPolicy(t)
	// 기록용 인가 서비스 자리에 /health/ready에 답하는 인가 서비스를 띄운다
	require.NoError(t, env.consentServer.Close())
	consent := startConsent(t)
	waitForHealth(t, 200, 30*time.Second)
	env.kratos.take()
	env.hydra.take()

	t.Run("모두 준비됐으면 /health/ready는 policy 서비스를 거치지 않고 대상을 한 번씩 확인해 200으로 답한다", func(t *testing.T) {
		before, checks := env.processStreams.Load(), readyChecks(env)
		resp := do(t, "GET", layout.ReadyPath, "", "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, "application/json", resp.contentType)
		require.JSONEq(t, `{"status":"ok"}`, resp.body)
		require.Equal(t, [2]int64{checks[0] + 1, checks[1] + 1}, readyChecks(env), "Kratos, Hydra가 받은 준비 확인 수")
		require.Equal(t, before, env.processStreams.Load(), "policy 서비스가 받은 ext_proc 스트림 수")
		require.Empty(t, env.kratos.take(), "Kratos로 전달된 요청")
		require.Empty(t, env.hydra.take(), "Hydra로 전달된 요청")
	})
	t.Run("Kratos, Hydra가 alive에 200, ready에 503으로 답하면 /health/alive는 200, /health/ready는 503으로 둘을 적는다", func(t *testing.T) {
		env.kratos.unready.Store(true)
		env.hydra.unready.Store(true)
		t.Cleanup(func() { env.kratos.unready.Store(false); env.hydra.unready.Store(false) })
		want := `{"errors":{"hydra":"` + notReady + `","kratos":"` + notReady + `"}}`
		for _, path := range []string{layout.ReadyPath, layout.ReadyPath + "?x=1"} {
			resp := do(t, "GET", path, "", "")
			require.Equal(t, 503, resp.status, "%s 응답 %+v", path, resp)
			require.Equal(t, want, resp.body, path)
		}
		// Envoy의 상태 검사가 한 번 이상 지나간 뒤에도 /health/alive는 그대로다
		time.Sleep(layout.HealthCheckInterval + time.Second)
		require.Equal(t, 200, do(t, "GET", layout.AlivePath, "", "").status)
		require.Empty(t, env.hydra.take(), "Hydra로 전달된 요청")
	})
	t.Run("Kratos, Hydra가 ready에 다시 200으로 답하면 재시작 없이 다음 /health/ready가 200이다", func(t *testing.T) {
		resp := do(t, "GET", layout.ReadyPath, "", "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
	})
	t.Run("/health/ready는 요청을 받을 때만 대상을 확인한다", func(t *testing.T) {
		checks := readyChecks(env)
		time.Sleep(layout.HealthCheckInterval*2 + time.Second)
		require.Equal(t, checks, readyChecks(env), "요청이 없는 동안 Kratos, Hydra가 받은 준비 확인 수")
	})
	parent := t
	t.Run("policy 서비스가 멈추면 /health/ready는 503으로 policy를 적고, 다시 띄우면 200이다", func(t *testing.T) {
		env.policyServer.Stop()
		resp := do(t, "GET", layout.ReadyPath, "", "")
		require.Equal(t, 503, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"errors":{"policy":"연결할 수 없습니다."}}`, resp.body)
		env.servePolicy(parent)
		require.Equal(t, 200, do(t, "GET", layout.ReadyPath, "", "").status)
	})
	t.Run("인가 서비스가 멈추면 /health/alive와 /health/ready는 503이고, 다시 띄우면 200이다", func(t *testing.T) {
		require.NoError(t, consent.Close())
		waitForHealth(t, 503, healthDownWithin)
		resp := do(t, "GET", layout.ReadyPath, "", "")
		require.Equal(t, 503, resp.status, "응답 %+v", resp)
		require.Equal(t, connectFailure, resp.body)
		serve(parent, layout.ConsentPort, consentServer)
		waitForHealth(t, 200, healthUpWithin)
		require.Equal(t, 200, do(t, "GET", layout.ReadyPath, "", "").status)
	})
}

func TestEnvoyWithFeaturesPolicyReady(t *testing.T) {
	env := startPolicy(t)
	require.NoError(t, env.consentServer.Close())
	startConsent(t)
	waitForHealth(t, 200, 30*time.Second)
	parent := t

	t.Run("hook-client와 Smokescreen까지 준비됐으면 ORIGIN_HEADER_NAME 헤더 없는 /health/ready도 policy 서비스를 거치지 않고 200이다",
		func(t *testing.T) {
			before := env.processStreams.Load()
			resp := sendRaw(t, "GET", layout.ReadyPath, http.Header{}, "")
			require.NoError(t, resp.err, "응답 %+v", resp)
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			require.JSONEq(t, `{"status":"ok"}`, resp.body)
			require.Equal(t, before, env.processStreams.Load(), "policy 서비스가 받은 ext_proc 스트림 수")
		})
	t.Run("hook-client가 멈추면 /health/ready는 503으로 hook-client를 적고, 다시 띄우면 200이다", func(t *testing.T) {
		env.hookClient.Stop()
		resp := do(t, "GET", layout.ReadyPath, "", "")
		require.Equal(t, 503, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"errors":{"hook-client":"연결할 수 없습니다."}}`, resp.body)
		env.hookClient = startHookClient(parent)
		require.Equal(t, 200, do(t, "GET", layout.ReadyPath, "", "").status)
	})
}

func TestEnvoyWithHydraReady(t *testing.T) {
	startConsent(t)
	startHydraPolicy(t)
	waitForHealth(t, 200, 30*time.Second)
	resp := do(t, "GET", layout.ReadyPath, "", "")
	require.Equal(t, 200, resp.status, "실제 Kratos, Hydra로 확인한 /health/ready 응답 %+v", resp)
	require.JSONEq(t, `{"status":"ok"}`, resp.body)
}
