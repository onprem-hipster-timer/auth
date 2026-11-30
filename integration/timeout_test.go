//go:build integration

package integration

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/layout"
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
		if resp.status != 504 || took < 14*time.Second || took > 16*time.Second {
			t.Fatalf("응답 %d, %s 걸림", resp.status, took)
		}
	})

	t.Run("whoami가 15초 안에 답하지 않으면 설정 제출은 Kratos에 닿지 않고 15초쯤에 502로 답한다", func(t *testing.T) {
		sent := time.Now()
		resp := send(t, "POST", "/identity/self-service/settings?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Session-Token": {"slow"},
		}, `{"method":"password","password":"New-Pass-123"}`)
		took := time.Since(sent)
		got := env.kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.status, resp.body, took)
		if resp.status != 502 || resp.body != `{"detail":"Authentication service unavailable"}` || took < 15*time.Second || took > 17*time.Second ||
			len(got) != 1 || got[0].uri != "/sessions/whoami" {
			t.Fatalf("응답 %d %s, %s 걸림, Kratos가 받은 요청: %+v", resp.status, resp.body, took, got)
		}
	})
}

func TestEnvoyWithPolicyEnvoyTimeouts(t *testing.T) {
	env := startPolicy(t)

	t.Run("policy 서비스가 요청 헤더에 27초 안에 답하지 않으면 Kratos에 닿지 않고 Envoy가 504로 답한다", func(t *testing.T) {
		sent := time.Now()
		resp := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Test-Policy-Delay": {(layout.MessageTimeout + time.Second).String()}}, "")
		took := time.Since(sent)
		got := env.kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.status, resp.body, took)
		if resp.err != nil || resp.status != 504 || took < layout.MessageTimeout-time.Second || took > layout.MessageTimeout+time.Second || len(got) != 0 {
			t.Fatalf("응답 %d, %s 걸림, Kratos가 받은 요청 %d개", resp.status, took, len(got))
		}
	})

	t.Run("본문을 보내다 멈춘 제출은 Kratos에 닿지 않고 60초쯤에 Envoy가 408로 답한다", func(t *testing.T) {
		body, writer := io.Pipe()
		defer func() { _ = writer.Close() }()
		go func() { _, _ = writer.Write([]byte(`{"method":"password",`)) }()
		req, err := http.NewRequestWithContext(t.Context(), "POST", envoyURL+"/identity/self-service/login?flow=a", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		sent := time.Now()
		resp, err := client.Do(req)
		took := time.Since(sent)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		got := env.kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.StatusCode, data, took)
		// Envoy의 타이머는 밀리초 단위로 맞춰 조금 일찍 끝날 수 있어, 60초 앞뒤 1초 안에 답했는지 본다
		if resp.StatusCode != 408 || took < 59*time.Second || took > 61*time.Second || len(got) != 0 {
			t.Fatalf("응답 %d, %s 걸림, Kratos가 받은 요청 %d개", resp.StatusCode, took, len(got))
		}
	})
}

func TestEnvoyWithPolicyStopped(t *testing.T) {
	env := startPolicy(t)

	t.Run("policy 서비스가 멈추면 Envoy는 Kratos로 넘기지 않고 500으로 거절한다", func(t *testing.T) {
		env.policyServer.Stop()
		resp := do(t, "GET", "/identity/sessions/whoami", "", "")
		got := env.kratos.take()
		t.Logf("응답: %d %s, Kratos가 받은 요청: %+v", resp.status, resp.body, got)
		if resp.status != 500 || len(got) != 0 {
			t.Fatalf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		}
	})
	t.Run("policy 서비스가 멈춰도 Hydra와 승인 서비스로 가는 요청은 전달한다", func(t *testing.T) {
		env.policyServer.Stop()
		token := do(t, "POST", "/oauth2/token", "application/x-www-form-urlencoded", "grant_type=x")
		consent := do(t, "GET", "/consent?consent_challenge=c", "", "")
		atHydra, atConsent := env.hydra.take(), env.consent.take()
		if token.status != 200 || consent.status != 200 || len(atHydra) != 1 || atHydra[0].uri != "/oauth2/token" ||
			len(atConsent) != 1 || atConsent[0].uri != "/consent?consent_challenge=c" {
			t.Fatalf("응답 %d, %d, Hydra가 받은 요청: %+v, 승인 서비스가 받은 요청: %+v", token.status, consent.status, atHydra, atConsent)
		}
	})
}
