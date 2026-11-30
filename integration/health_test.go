//go:build integration

package integration

import (
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// 대상이 멈춘 뒤 HealthPath가 503이 되기까지, 다시 뜬 뒤 200이 되기까지 걸리는 가장 긴 시간(검사 간격의 차이에 1초 여유를 더한다).
const (
	healthDownWithin = layout.HealthCheckInterval*layout.HealthCheckUnhealthyAt + layout.HealthCheckTimeout + time.Second
	healthUpWithin   = layout.HealthCheckInterval*layout.HealthCheckHealthyAt + time.Second
)

// waitForHealth는 HealthPath가 status로 답할 때까지 100ms마다 요청하고 걸린 시간을 반환한다. within 안에 바뀌지 않으면 실패한다.
func waitForHealth(t *testing.T, status int, within time.Duration) time.Duration {
	t.Helper()
	start := time.Now()
	for time.Since(start) < within {
		if r := doQuietly(t, "GET", layout.HealthPath, "", ""); r.err == nil && r.status == status {
			return time.Since(start)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s 안에 %s가 %d로 답하지 않음", within, layout.HealthPath, status)
	return 0
}

func TestEnvoyWithPolicyHealth(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)
	env.kratos.take()
	env.hydra.take()

	t.Run("모두 정상이면 /healthz는 200이고 policy 서비스, 승인 서비스, Kratos, Hydra로 전달하지 않는다", func(t *testing.T) {
		before := env.processStreams.Load()
		for _, method := range []string{"GET", "HEAD", "POST"} {
			if resp := send(t, method, layout.HealthPath, http.Header{"X-Client-Ip": {"203.0.113.9"}}, ""); resp.err != nil || resp.status != 200 {
				t.Fatalf("%s 응답: %+v", method, resp)
			}
		}
		// Envoy의 상태 검사 요청이 한 번 이상 지나가도록 기다린다
		time.Sleep(layout.HealthCheckInterval + time.Second)
		streams, kratos, hydra := env.processStreams.Load()-before, env.kratos.take(), env.hydra.take()
		if streams != 0 || len(kratos) != 0 || len(hydra) != 0 || len(env.consent.take()) != 0 {
			t.Fatalf("policy 서비스가 받은 스트림 %d개, Kratos가 받은 요청 %+v, Hydra가 받은 요청 %+v", streams, kratos, hydra)
		}
	})

	t.Run("쿼리 문자열이 붙은 /healthz는 policy 서비스를 거치지 않고 Hydra로 전달한다", func(t *testing.T) {
		before := env.processStreams.Load()
		resp := do(t, "GET", layout.HealthPath+"?x=1", "", "")
		got := env.hydra.take()
		if resp.status != 200 || resp.body != `{"upstream":true}` || len(got) != 1 || got[0].uri != layout.HealthPath+"?x=1" ||
			env.processStreams.Load() != before {
			t.Fatalf("응답 %d %s, Hydra가 받은 요청 %+v", resp.status, resp.body, got)
		}
	})

	// 다시 띄운 서버는 하위 테스트가 아니라 이 테스트가 끝날 때 닫는다
	parent := t
	t.Run("policy 서비스가 멈추면 /healthz는 503이고 policy 서비스가 검사하는 Kratos 요청은 전과 같이 500으로 거절되며, 다시 띄우면 /healthz는 200이다", func(t *testing.T) {
		env.policyServer.Stop()
		took := waitForHealth(t, 503, healthDownWithin)
		resp := do(t, "GET", "/identity/self-service/login?flow=a", "", "")
		got := env.kratos.take()
		t.Logf("503까지 %s, Kratos로 가는 요청의 응답 %d %q", took, resp.status, resp.body)
		if resp.status != 500 || resp.body != "" || len(got) != 0 {
			t.Errorf("응답 %d, Kratos가 받은 요청 %+v", resp.status, got)
		}
		env.servePolicy(parent)
		t.Logf("200까지 %s", waitForHealth(t, 200, healthUpWithin))
	})

	for _, c := range upstreamFailures(parent, env) {
		t.Run(c.name, func(t *testing.T) {
			c.fail()
			took := waitForHealth(t, 503, healthDownWithin)
			resp := do(t, "GET", c.path, "", "")
			t.Logf("503까지 %s, 요청의 응답 %d %q", took, resp.status, resp.body)
			if resp.status != c.status || resp.body != c.body {
				t.Errorf("응답 %d %s", resp.status, resp.body)
			}
			c.recover()
			t.Logf("200까지 %s", waitForHealth(t, 200, healthUpWithin))
			env.kratos.take()
			env.hydra.take()
		})
	}
}

// connectFailure는 대상에 연결하지 못했을 때 Envoy가 503과 함께 보내는 본문이다.
const connectFailure = "upstream connect error or disconnect/reset before headers. reset reason: remote connection failure"

type upstreamFailure struct {
	name    string
	fail    func()
	recover func()
	path    string
	status  int
	body    string
}

// upstreamFailures는 기록용 Kratos·Hydra·승인 서비스가 상태 검사에 503으로 답하거나 멈추는 경우와, 그때 그쪽으로 가는 요청이 받는 응답이다.
// 다시 띄운 서버는 t가 끝날 때 닫는다.
func upstreamFailures(t *testing.T, env *policyEnv) []upstreamFailure {
	return []upstreamFailure{
		{
			"Kratos가 상태 검사에 503으로 답하면 /healthz는 503이고 Kratos로 가는 요청은 전과 같이 전달되며, 다시 200으로 답하면 /healthz는 200이다",
			func() { env.kratos.unhealthy.Store(true) }, func() { env.kratos.unhealthy.Store(false) },
			"/identity/sessions/whoami", 200, `{"upstream":true}`,
		},
		{
			"Kratos가 멈추면 /healthz는 503이고 Kratos로 가는 요청은 전과 같이 503이며, 다시 띄우면 /healthz는 200이다",
			func() { _ = env.kratosServer.Close() }, func() { env.kratosServer = serve(t, layout.KratosPort, env.kratos) },
			"/identity/sessions/whoami", 503, connectFailure,
		},
		{
			"승인 서비스가 멈추면 /healthz는 503이고 승인 서비스로 가는 요청은 전과 같이 503이며, 다시 띄우면 /healthz는 200이다",
			func() { _ = env.consentServer.Close() }, func() { env.consentServer = serve(t, layout.ConsentPort, env.consent) },
			layout.ConsentPath, 503, connectFailure,
		},
		{
			"Hydra가 상태 검사에 503으로 답하면 /healthz는 503이고 Hydra로 가는 요청은 전과 같이 전달되며, 다시 200으로 답하면 /healthz는 200이다",
			func() { env.hydra.unhealthy.Store(true) }, func() { env.hydra.unhealthy.Store(false) },
			"/oauth2/token", 200, `{"upstream":true}`,
		},
		{
			"Hydra가 멈추면 /healthz는 503이고 Hydra로 가는 요청은 전과 같이 503이며, 다시 띄우면 /healthz는 200이다",
			func() { _ = env.hydraServer.Close() }, func() { env.hydraServer = serve(t, layout.HydraPort, env.hydra) },
			"/oauth2/token", 503, connectFailure,
		},
	}
}

func TestEnvoyWithHydraHealth(t *testing.T) {
	startConsent(t)
	policyServer := startHydraPolicy(t)
	parent := t
	t.Logf("policy 서비스를 띄운 뒤 200까지 %s", waitForHealth(t, 200, 30*time.Second))

	for _, c := range []struct{ name, url string }{
		{"Kratos", "http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort)) + layout.HealthPath},
		{"Hydra", "http://" + net.JoinHostPort(layout.HydraHost, strconv.Itoa(layout.HydraPort)) + layout.HealthPath},
	} {
		t.Run(c.name+"는 공개 포트의 /healthz에 404로 답한다", func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), "GET", c.url, http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != 404 {
				t.Fatalf("응답 %d", resp.StatusCode)
			}
		})
	}

	t.Run("policy 서비스가 멈추면 /healthz는 503이고, 다시 띄우면 200이다", func(t *testing.T) {
		policyServer.Stop()
		t.Logf("503까지 %s", waitForHealth(t, 503, healthDownWithin))
		startHydraPolicy(parent)
		t.Logf("200까지 %s", waitForHealth(t, 200, healthUpWithin))
	})
}
