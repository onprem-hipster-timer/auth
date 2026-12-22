//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// Envoy가 상태 확인 요청에 직접 답하는 본문.
const (
	healthy     = `{"status":"ok"}`
	unavailable = `{"status":"unavailable"}`
)

// requireUnavailable은 resp의 본문이 unavailable이고 JSON이라고 알리는지 확인한다.
func requireUnavailable(t *testing.T, resp reply) {
	t.Helper()
	require.Equal(t, unavailable, resp.body, "응답 %+v", resp)
	require.Equal(t, "application/json", resp.contentType, "응답 %+v", resp)
}

// requireAliveBody는 layout.AlivePath가 쿼리 문자열과 메서드에 상관없이 status와 body로 답하고 HEAD에는 본문을 보내지 않는지 확인한다.
func requireAliveBody(t *testing.T, status int, body string) {
	t.Helper()
	for _, r := range []struct{ method, path, body string }{
		{"GET", layout.AlivePath, body},
		{"GET", layout.AlivePath + "?x=1", body},
		{"POST", layout.AlivePath, body},
		{"HEAD", layout.AlivePath, ""},
	} {
		resp := do(t, r.method, r.path, "", "")
		require.Equal(t, status, resp.status, "%s %s 응답 %+v", r.method, r.path, resp)
		require.Equal(t, r.body, resp.body, "%s %s 응답 %+v", r.method, r.path, resp)
		require.Equal(t, "application/json", resp.contentType, "%s %s 응답 %+v", r.method, r.path, resp)
	}
}

func TestEnvoyWithPolicyHealthBody(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)

	t.Run("모두 정상이면 /health/alive의 본문은 상태가 ok인 JSON이고 HEAD에는 본문이 없다", func(t *testing.T) {
		requireAliveBody(t, 200, healthy)
	})
	t.Run("인가 서비스가 멈추면 /health/alive의 본문은 상태가 unavailable인 JSON이고 HEAD에는 본문이 없다", func(t *testing.T) {
		require.NoError(t, env.consentServer.Close())
		waitForHealth(t, 503, healthDownWithin)
		requireAliveBody(t, 503, unavailable)
		waitReadyToken()
		resp := do(t, "HEAD", layout.ReadyPath, "", "")
		require.Equal(t, 503, resp.status, "/health/ready 응답 %+v", resp)
		require.Empty(t, resp.body, "/health/ready 응답 %+v", resp)
	})
}

func TestEnvoyWithPolicyReadyBody(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)

	t.Run("Hydra가 답하지 않고 연결을 끊으면 /health/ready는 503이고 본문은 상태가 unavailable인 JSON이다", func(t *testing.T) {
		answerReady(t, env.hydra, func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
		resp := doReady(t, layout.ReadyPath)
		require.Equal(t, 503, resp.status, "응답 %+v", resp)
		requireUnavailable(t, resp)
	})
	t.Run("Kratos가 404로 답하면 /health/ready는 Hydra에 묻지 않고 Kratos의 404와 본문으로 답한다", func(t *testing.T) {
		env.hydra.take()
		answerReady(t, env.kratos, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
		})
		resp := doReady(t, layout.ReadyPath)
		require.Equal(t, 404, resp.status, "응답 %+v", resp)
		require.Equal(t, "not found", resp.body)
		require.Empty(t, env.hydra.take(), "Hydra가 받은 요청")
	})
}

func TestEnvoyWithPolicyOtherBodies(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)
	require.NoError(t, env.kratosServer.Close())
	require.NoError(t, env.hydraServer.Close())
	require.NoError(t, env.consentServer.Close())
	env.policyServer.Stop()
	waitForHealth(t, 503, healthDownWithin)

	for _, c := range []struct {
		path              string
		status            int
		body, contentType string
	}{
		{"/", 404, "", ""},
		{"/identity/admin/identities", 404, "", ""},
		{"/identity/health/alive", 503, connectFailure, "text/plain"},
		{"/identity/health/ready", 503, connectFailure, "text/plain"},
		{"/identity/self-service/login", 500, "", ""},
		{"/consent", 503, connectFailure, "text/plain"},
		{"/health/alive/", 503, connectFailure, "text/plain"},
		{"/health/ready/", 503, connectFailure, "text/plain"},
		{"/oauth2/token", 503, connectFailure, "text/plain"},
	} {
		t.Run("모든 대상이 멈췄을 때 "+c.path+"에 Envoy가 답하는 본문은 상태 확인 응답과 다르다", func(t *testing.T) {
			resp := do(t, "GET", c.path, "", "")
			require.Equal(t, c.status, resp.status, "응답 %+v", resp)
			require.Equal(t, c.body, resp.body)
			require.Equal(t, c.contentType, resp.contentType)
		})
	}
}
