//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"google.golang.org/grpc"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// startHydraPolicy는 규칙을 켜지 않은 policy 서비스를 띄우고 그 gRPC 서버를 반환한다. 테스트가 끝나면 멈춘다.
func startHydraPolicy(t *testing.T) *grpc.Server {
	t.Helper()
	policyServer := policy.NewGRPCServer(&policy.Server{Courier: &policy.MailSubmitHook{}, Limiter: policy.NewSubmitLimiter(policy.NewMemoryLimitStore(), policy.DefaultLimits)})
	policyListener := listen(t, layout.PolicyPort)
	go func() { _ = policyServer.Serve(policyListener) }()
	t.Cleanup(policyServer.Stop)
	return policyServer
}

func TestEnvoyWithHydra(t *testing.T) {
	startHydraPolicy(t)
	waitForEnvoy(t, "/health/ready")
	waitForEnvoy(t, "/identity/health/ready")

	var config struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	t.Run("/.well-known/openid-configuration은 Envoy 루트 주소를 issuer로, 그 아래 주소를 jwks_uri로 돌려준다", func(t *testing.T) {
		resp := send(t, "GET", "/.well-known/openid-configuration", http.Header{}, "")
		if resp.err != nil || resp.status != 200 || json.Unmarshal([]byte(resp.body), &config) != nil {
			t.Fatalf("응답: %+v", resp)
		}
		if config.Issuer != envoyURL+"/" || config.JWKSURI != envoyURL+"/.well-known/jwks.json" {
			t.Fatalf("issuer %q, jwks_uri %q", config.Issuer, config.JWKSURI)
		}
	})

	t.Run("jwks_uri의 경로를 Envoy로 요청하면 서명 키를 하나 이상 돌려준다", func(t *testing.T) {
		resp := send(t, "GET", strings.TrimPrefix(config.JWKSURI, envoyURL), http.Header{}, "")
		var jwks struct {
			Keys []struct {
				Kid string `json:"kid"`
			} `json:"keys"`
		}
		if resp.err != nil || resp.status != 200 || json.Unmarshal([]byte(resp.body), &jwks) != nil || len(jwks.Keys) == 0 || jwks.Keys[0].Kid == "" {
			t.Fatalf("응답: %+v", resp)
		}
	})

	// 두 서버의 /health/ready는 같은 본문이라, 없는 경로에 답하는 404 본문으로 어느 서버인지 가린다
	// (Hydra는 HTML "404 - Route not found", Kratos는 text/plain "404 page not found")
	servers := []struct {
		name, prefix, notFound string
	}{
		{"Hydra", "", "404 - Route not found"},
		{"Kratos", "/identity", "404 page not found"},
	}
	for _, s := range servers {
		t.Run(s.prefix+"/health/ready는 "+s.name+"가 200으로 답하고, 같은 접두사의 없는 경로에는 "+s.name+"의 404 본문이 온다", func(t *testing.T) {
			ready := send(t, "GET", s.prefix+"/health/ready", http.Header{}, "")
			missing := send(t, "GET", s.prefix+"/no-such-path", http.Header{}, "")
			if ready.err != nil || ready.status != 200 || ready.body != `{"status":"ok"}`+"\n" {
				t.Fatalf("health 응답: %+v", ready)
			}
			if missing.err != nil || missing.status != 404 || !strings.Contains(missing.body, s.notFound) {
				t.Fatalf("없는 경로 응답: %d %s", missing.status, missing.body)
			}
		})
	}

	t.Run("/identity/.well-known/openid-configuration은 Kratos에 가서 404다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/.well-known/openid-configuration", http.Header{}, "")
		if resp.err != nil || resp.status != 404 || !strings.Contains(resp.body, "404 page not found") {
			t.Fatalf("응답: %d %s", resp.status, resp.body)
		}
	})
}
