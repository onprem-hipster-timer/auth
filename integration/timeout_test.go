//go:build integration

package integration

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestEnvoyWithPolicyUpstreamTimeouts(t *testing.T) {
	env := startPolicy(t)

	t.Run("Kratos가 15초 안에 답하지 않으면 Envoy가 504로 답한다", func(t *testing.T) {
		sent := time.Now()
		resp := do(t, "GET", "/identity/slow", "", "")
		took := time.Since(sent)
		env.kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.status, resp.body, took)
		// Envoy의 타이머는 밀리초 단위로 맞춰 15초보다 1ms쯤 일찍 끝날 수 있어, 15초 앞뒤 1초 안에 답했는지 본다
		require.Equal(t, 504, resp.status, "%s 걸림", took)
		require.GreaterOrEqual(t, took, 14*time.Second)
		require.LessOrEqual(t, took, 16*time.Second)
	})

	t.Run("whoami가 15초 안에 답하지 않으면 설정 제출은 Kratos에 닿지 않고 15초쯤에 502로 답한다", func(t *testing.T) {
		sent := time.Now()
		resp := send(t, "POST", "/identity/self-service/settings?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Session-Token": {"slow"},
		}, `{"method":"password","password":"New-Pass-123"}`)
		took := time.Since(sent)
		got := env.kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.status, resp.body, took)
		require.Equal(t, 502, resp.status, "%s, %s 걸림, Kratos가 받은 요청: %+v", resp.body, took, got)
		require.Equal(t, `{"detail":"Authentication service unavailable"}`, resp.body, "%s 걸림, Kratos가 받은 요청: %+v", took, got)
		require.GreaterOrEqual(t, took, 15*time.Second, "Kratos가 받은 요청: %+v", got)
		require.LessOrEqual(t, took, 17*time.Second, "Kratos가 받은 요청: %+v", got)
		require.Len(t, got, 1, "Kratos가 받은 요청")
		require.Equal(t, "/sessions/whoami", got[0].uri, "Kratos가 받은 요청: %+v", got)
	})
}

func TestEnvoyWithPolicyEnvoyTimeouts(t *testing.T) {
	env := startPolicy(t)

	t.Run("policy 서비스가 요청 헤더에 27초 안에 답하지 않으면 Kratos에 닿지 않고 Envoy가 504로 답한다", func(t *testing.T) {
		sent := time.Now()
		resp := send(t, "GET", "/identity/self-service/login?flow=a", http.Header{"X-Test-Policy-Delay": {(layout.MessageTimeout + time.Second).String()}}, "")
		took := time.Since(sent)
		got := env.kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.status, resp.body, took)
		require.NoError(t, resp.err, "%s 걸림, Kratos가 받은 요청 %d개", took, len(got))
		require.Equal(t, 504, resp.status, "%s 걸림, Kratos가 받은 요청 %d개", took, len(got))
		require.GreaterOrEqual(t, took, layout.MessageTimeout-time.Second)
		require.LessOrEqual(t, took, layout.MessageTimeout+time.Second)
		require.Empty(t, got, "Kratos가 받은 요청")
	})

	t.Run("본문을 보내다 멈춘 제출은 Kratos에 닿지 않고 60초쯤에 Envoy가 408로 답한다", func(t *testing.T) {
		body, writer := io.Pipe()
		defer func() { _ = writer.Close() }()
		go func() { _, _ = writer.Write([]byte(`{"method":"password",`)) }()
		req, err := http.NewRequestWithContext(t.Context(), "POST", envoyURL+"/identity/self-service/login?flow=a", body)
		require.NoError(t, err)
		req.Header = withTestAddress(t, http.Header{"Content-Type": {"application/json"}})
		sent := time.Now()
		resp, err := client.Do(req)
		took := time.Since(sent)
		require.NoError(t, err)
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		got := env.kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.StatusCode, data, took)
		// Envoy의 타이머는 밀리초 단위로 맞춰 조금 일찍 끝날 수 있어, 60초 앞뒤 1초 안에 답했는지 본다
		require.Equal(t, 408, resp.StatusCode, "%s 걸림, Kratos가 받은 요청 %d개", took, len(got))
		require.GreaterOrEqual(t, took, 59*time.Second)
		require.LessOrEqual(t, took, 61*time.Second)
		require.Empty(t, got, "Kratos가 받은 요청")
	})
}

func TestEnvoyWithPolicyStopped(t *testing.T) {
	env := startPolicy(t)

	t.Run("policy 서비스가 멈추면 Envoy는 policy 서비스가 검사하는 Kratos 요청을 넘기지 않고 500으로 거절한다", func(t *testing.T) {
		env.policyServer.Stop()
		resp := do(t, "GET", "/identity/self-service/login?flow=a", "", "")
		got := env.kratos.take()
		t.Logf("응답: %d %s, Kratos가 받은 요청: %+v", resp.status, resp.body, got)
		require.Equal(t, 500, resp.status, "Kratos가 받은 요청: %+v", got)
		require.Empty(t, got, "Kratos가 받은 요청")
	})
	t.Run("policy 서비스가 멈춰도 검사하지 않는 Kratos 요청과 Hydra, 인가 서비스로 가는 요청은 전달한다", func(t *testing.T) {
		env.policyServer.Stop()
		whoami := do(t, "GET", "/identity/sessions/whoami", "", "")
		token := do(t, "POST", "/oauth2/token", "application/x-www-form-urlencoded", "grant_type=x")
		consent := do(t, "GET", "/consent?consent_challenge=c", "", "")
		atKratos, atHydra, atConsent := env.kratos.take(), env.hydra.take(), env.consent.take()
		require.Equal(t, 200, whoami.status, "Kratos 응답, Hydra 응답 %d, 인가 서비스 응답 %d, Kratos가 받은 요청: %+v, Hydra가 받은 요청: %+v, 인가 서비스가 받은 요청: %+v", token.status, consent.status, atKratos, atHydra, atConsent)
		require.Equal(t, 200, token.status, "Hydra 응답, 인가 서비스 응답 %d, Kratos가 받은 요청: %+v, Hydra가 받은 요청: %+v, 인가 서비스가 받은 요청: %+v", consent.status, atKratos, atHydra, atConsent)
		require.Equal(t, 200, consent.status, "인가 서비스 응답, Kratos가 받은 요청: %+v, Hydra가 받은 요청: %+v, 인가 서비스가 받은 요청: %+v", atKratos, atHydra, atConsent)
		require.Len(t, atKratos, 1, "Kratos가 받은 요청")
		require.Equal(t, "/sessions/whoami", atKratos[0].uri, "Kratos가 받은 요청: %+v", atKratos)
		require.Len(t, atHydra, 1, "Hydra가 받은 요청")
		require.Equal(t, "/oauth2/token", atHydra[0].uri, "Hydra가 받은 요청: %+v", atHydra)
		require.Len(t, atConsent, 1, "인가 서비스가 받은 요청")
		require.Equal(t, "/consent?consent_challenge=c", atConsent[0].uri, "인가 서비스가 받은 요청: %+v", atConsent)
	})
}
