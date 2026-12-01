//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesPolicyCORSPreflight(t *testing.T) {
	env := startPolicy(t)

	for _, path := range []string{"/identity/self-service/login?flow=a", "/oauth2/token"} {
		t.Run("허용한 출처의 "+path+" 사전 요청은 policy 서비스를 호출하지 않고 Envoy가 허용 메서드, 헤더, 자격 증명으로 응답한다", func(t *testing.T) {
			before := env.processStreams.Load()
			resp := preflight(t, path, allowedOrigin)
			kratos, hydra := env.kratos.take(), env.hydra.take()
			require.Equal(t, 200, resp.status, "응답 %v, Kratos %d개, Hydra %d개", resp.header, len(kratos), len(hydra))
			require.Equal(t, allowedOrigin, resp.header.Get("Access-Control-Allow-Origin"), "응답 %v", resp.header)
			require.Equal(t, "GET, POST, DELETE", resp.header.Get("Access-Control-Allow-Methods"), "응답 %v", resp.header)
			require.Equal(t, "content-type, accept, authorization, x-session-token, x-turnstile-token", resp.header.Get("Access-Control-Allow-Headers"), "응답 %v", resp.header)
			require.Equal(t, "true", resp.header.Get("Access-Control-Allow-Credentials"), "응답 %v", resp.header)
			require.Equal(t, before, env.processStreams.Load(), "policy 서비스가 받은 스트림 수")
			require.Empty(t, kratos, "Kratos가 받은 요청")
			require.Empty(t, hydra, "Hydra가 받은 요청")
		})
		t.Run("허용하지 않은 출처의 "+path+" 사전 요청은 policy 서비스를 호출하지 않고 Access-Control-Allow-Origin 없이 Envoy가 응답한다", func(t *testing.T) {
			before := env.processStreams.Load()
			resp := preflight(t, path, otherOrigin)
			kratos, hydra := env.kratos.take(), env.hydra.take()
			require.Equal(t, 200, resp.status, "응답 %v, Kratos %d개, Hydra %d개", resp.header, len(kratos), len(hydra))
			require.Nil(t, resp.header.Values("Access-Control-Allow-Origin"), "응답 %v", resp.header)
			require.Equal(t, before, env.processStreams.Load(), "policy 서비스가 받은 스트림 수")
			require.Empty(t, kratos, "Kratos가 받은 요청")
			require.Empty(t, hydra, "Hydra가 받은 요청")
		})
	}

	t.Run("허용한 출처의 사전 요청은 IP별 요청 제한에 집계하지 않는다", func(t *testing.T) {
		for range 70 {
			preflight(t, "/identity/self-service/login/api", allowedOrigin)
		}
		resp := send(t, "POST", "/identity/self-service/login/api", http.Header{}, "")
		env.kratos.take()
		require.Equal(t, 200, resp.status, "응답 %s", resp.body)
	})
}

func TestEnvoyWithFeaturesPolicyCORSResponses(t *testing.T) {
	env := startPolicy(t)

	for _, path := range []string{"/identity/sessions/whoami", "/oauth2/token"} {
		t.Run("허용한 출처의 "+path+" 요청 응답에는 CORS 헤더가 있다", func(t *testing.T) {
			assertCORS(t, send(t, "GET", path, withOrigin(allowedOrigin, nil), ""))
		})
		for _, origin := range []string{otherOrigin, ""} {
			t.Run("Origin이 "+origin+"인 "+path+" 요청 응답에는 CORS 헤더가 없다", func(t *testing.T) {
				assertNoCORS(t, send(t, "GET", path, withOrigin(origin, nil), ""))
			})
		}
	}
	env.kratos.take()
	env.hydra.take()

	t.Run("policy 서비스가 400 invalid_method로 거부한 응답에도 CORS 헤더가 있다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/login?flow=a&x=1", withOrigin(allowedOrigin, http.Header{"Content-Type": {"application/json"}}), `{}`)
		require.Equal(t, 400, resp.status, "응답 %s", resp.body)
		require.Contains(t, resp.body, "invalid_method")
		assertCORS(t, resp)
	})

	t.Run("식별자별 요청 제한으로 거부한 429 응답에도 CORS 헤더가 있다", func(t *testing.T) {
		header := withOrigin(allowedOrigin, http.Header{"Content-Type": {"application/json"}, "X-Forwarded-For": {"203.0.113.90"}})
		body := `{"method":"password","identifier":"cors@example.com","password":"x"}`
		var resp reply
		for range 6 {
			resp = send(t, "POST", "/identity/self-service/login?flow=a", header, body)
		}
		env.kratos.take()
		require.Equal(t, 429, resp.status, "응답 %s", resp.body)
		require.NotEmpty(t, resp.header.Get("Retry-After"), "응답 %v", resp.header)
		assertCORS(t, resp)
	})

	t.Run("IP별 요청 제한으로 Envoy가 거부한 429 응답에도 CORS 헤더가 있다", func(t *testing.T) {
		_, resp := untilLimited(t, "/identity/self-service/login/api", func(int) http.Header {
			return withOrigin(allowedOrigin, http.Header{"X-Forwarded-For": {"203.0.113.91"}})
		})
		env.kratos.take()
		requireRateLimited(t, resp)
		assertCORS(t, resp)
	})
}

func TestEnvoyWithFeaturesPolicyCORSErrors(t *testing.T) {
	env := startPolicy(t)

	t.Run("Envoy가 본문 크기 제한으로 응답한 413에도 CORS 헤더가 있다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/login?flow=a", withOrigin(allowedOrigin, http.Header{"Content-Type": {"application/json"}}),
			passwordBody(2_000_000))
		got := env.kratos.take()
		require.Equal(t, 413, resp.status, "Kratos %d개", len(got))
		require.Empty(t, got, "Kratos가 받은 요청")
		assertCORS(t, resp)
	})

	t.Run("Kratos가 응답하지 않아 Envoy가 응답한 504에도 CORS 헤더가 있다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/slow", withOrigin(allowedOrigin, nil), "")
		env.kratos.take()
		require.Equal(t, 504, resp.status)
		assertCORS(t, resp)
	})

	t.Run("policy 서비스가 멈춰 Envoy가 응답한 500에도 CORS 헤더가 있다", func(t *testing.T) {
		env.policyServer.Stop()
		resp := send(t, "GET", "/identity/self-service/login?flow=a", withOrigin(allowedOrigin, nil), "")
		got := env.kratos.take()
		require.Equal(t, 500, resp.status, "Kratos %d개", len(got))
		require.Empty(t, got, "Kratos가 받은 요청")
		assertCORS(t, resp)
	})
}
