//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// 허용한 출처(features.env의 CORS_ALLOWED_ORIGINS 첫 항목)와 허용하지 않은 출처.
var (
	allowedOrigin = strings.Split(policy.CORSAllowedOriginsEnv.Value(), ",")[0]
	otherOrigin   = "https://other.example.com"
)

// preflight는 origin의 사전 요청(OPTIONS)을 path로 보낸다.
func preflight(t *testing.T, path, origin string) reply {
	t.Helper()
	return send(t, "OPTIONS", path, http.Header{
		"Origin":                         {origin},
		"Access-Control-Request-Method":  {"POST"},
		"Access-Control-Request-Headers": {"content-type,x-session-token,x-turnstile-token"},
	}, "")
}

// withOrigin은 Origin을 붙인 요청 헤더다.
func withOrigin(origin string, header http.Header) http.Header {
	header = header.Clone()
	if header == nil {
		header = http.Header{}
	}
	if origin != "" {
		header.Set("Origin", origin)
	}
	return header
}

// assertCORS는 resp에 allowedOrigin과 자격 증명을 허용하는 CORS 응답 헤더가 있는지 검사한다.
func assertCORS(t *testing.T, resp reply) {
	t.Helper()
	if resp.err != nil || resp.header.Get("Access-Control-Allow-Origin") != allowedOrigin ||
		resp.header.Get("Access-Control-Expose-Headers") != "retry-after" || resp.header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("응답 %d %v", resp.status, resp.header)
	}
}

// assertNoCORS는 resp에 CORS 응답 헤더가 하나도 없는지 검사한다.
func assertNoCORS(t *testing.T, resp reply) {
	t.Helper()
	for name := range resp.header {
		if strings.HasPrefix(strings.ToLower(name), "access-control-") {
			t.Fatalf("응답 %d에 %s 헤더가 있음: %v", resp.status, name, resp.header)
		}
	}
}

func TestEnvoyWithFeaturesPolicyCORSPreflight(t *testing.T) {
	env := startPolicy(t)

	for _, path := range []string{"/identity/self-service/login?flow=a", "/oauth2/token"} {
		t.Run("허용한 출처의 "+path+" 사전 요청은 policy 서비스를 호출하지 않고 Envoy가 허용 메서드, 헤더, 자격 증명으로 응답한다", func(t *testing.T) {
			before := env.processStreams.Load()
			resp := preflight(t, path, allowedOrigin)
			kratos, hydra := env.kratos.take(), env.hydra.take()
			if resp.status != 200 || resp.header.Get("Access-Control-Allow-Origin") != allowedOrigin ||
				resp.header.Get("Access-Control-Allow-Methods") != "GET, POST, DELETE" ||
				resp.header.Get("Access-Control-Allow-Headers") != "content-type, accept, authorization, x-session-token, x-turnstile-token" ||
				resp.header.Get("Access-Control-Allow-Credentials") != "true" ||
				env.processStreams.Load() != before || len(kratos) != 0 || len(hydra) != 0 {
				t.Fatalf("응답 %d %v, Kratos %d개, Hydra %d개", resp.status, resp.header, len(kratos), len(hydra))
			}
		})
		t.Run("허용하지 않은 출처의 "+path+" 사전 요청은 policy 서비스를 호출하지 않고 Access-Control-Allow-Origin 없이 Envoy가 응답한다", func(t *testing.T) {
			before := env.processStreams.Load()
			resp := preflight(t, path, otherOrigin)
			kratos, hydra := env.kratos.take(), env.hydra.take()
			if resp.status != 200 || resp.header.Values("Access-Control-Allow-Origin") != nil ||
				env.processStreams.Load() != before || len(kratos) != 0 || len(hydra) != 0 {
				t.Fatalf("응답 %d %v, Kratos %d개, Hydra %d개", resp.status, resp.header, len(kratos), len(hydra))
			}
		})
	}

	t.Run("허용한 출처의 사전 요청은 IP별 요청 제한에 집계하지 않는다", func(t *testing.T) {
		for range 70 {
			preflight(t, "/identity/self-service/login/api", allowedOrigin)
		}
		resp := send(t, "POST", "/identity/self-service/login/api", http.Header{}, "")
		env.kratos.take()
		if resp.status != 200 {
			t.Fatalf("응답 %d %s", resp.status, resp.body)
		}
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

	t.Run("policy 서비스가 400 invalid_request_body로 거부한 응답에도 CORS 헤더가 있다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/login?flow=a&x=1", withOrigin(allowedOrigin, http.Header{"Content-Type": {"application/json"}}), `{}`)
		if resp.status != 400 || !strings.Contains(resp.body, "invalid_request_body") {
			t.Fatalf("응답 %d %s", resp.status, resp.body)
		}
		assertCORS(t, resp)
	})

	t.Run("식별자별 요청 제한으로 거부한 429 응답에도 CORS 헤더가 있다", func(t *testing.T) {
		header := withOrigin(allowedOrigin, http.Header{"Content-Type": {"application/json"}, "X-Client-Ip": {"203.0.113.90"}})
		body := `{"method":"password","identifier":"cors@example.com","password":"x"}`
		var resp reply
		for range 6 {
			resp = send(t, "POST", "/identity/self-service/login?flow=a", header, body)
		}
		env.kratos.take()
		if resp.status != 429 || resp.header.Get("Retry-After") == "" {
			t.Fatalf("응답 %d %s", resp.status, resp.body)
		}
		assertCORS(t, resp)
	})
}

func TestEnvoyWithFeaturesPolicyCORSErrors(t *testing.T) {
	env := startPolicy(t)

	t.Run("Envoy가 본문 크기 제한으로 응답한 413에도 CORS 헤더가 있다", func(t *testing.T) {
		resp := send(t, "POST", "/identity/self-service/login?flow=a", withOrigin(allowedOrigin, http.Header{"Content-Type": {"application/json"}}),
			passwordBody(2_000_000))
		if got := env.kratos.take(); resp.status != 413 || len(got) != 0 {
			t.Fatalf("응답 %d, Kratos %d개", resp.status, len(got))
		}
		assertCORS(t, resp)
	})

	t.Run("Kratos가 응답하지 않아 Envoy가 응답한 504에도 CORS 헤더가 있다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/slow", withOrigin(allowedOrigin, nil), "")
		env.kratos.take()
		if resp.status != 504 {
			t.Fatalf("응답 %d", resp.status)
		}
		assertCORS(t, resp)
	})

	t.Run("policy 서비스가 멈춰 Envoy가 응답한 500에도 CORS 헤더가 있다", func(t *testing.T) {
		env.policyServer.Stop()
		resp := send(t, "GET", "/identity/self-service/login?flow=a", withOrigin(allowedOrigin, nil), "")
		if got := env.kratos.take(); resp.status != 500 || len(got) != 0 {
			t.Fatalf("응답 %d, Kratos %d개", resp.status, len(got))
		}
		assertCORS(t, resp)
	})
}
