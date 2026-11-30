//go:build integration

package integration

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"google.golang.org/grpc"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// hydraClients는 Hydra 관리 API의 OAuth 2.0 클라이언트 주소다.
var hydraClients = "http://127.0.0.1:" + strconv.Itoa(layout.HydraAdminPort) + "/admin/clients"

// newCredentialsClient는 Hydra 관리 API로 client_credentials 클라이언트를 만들고 id와 secret을 반환한다.
func newCredentialsClient(t *testing.T) (id, secret string) {
	t.Helper()
	body := `{"grant_types":["client_credentials"],"token_endpoint_auth_method":"client_secret_post"}`
	req, err := http.NewRequestWithContext(t.Context(), "POST", hydraClients, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var created struct {
		ID     string `json:"client_id"`
		Secret string `json:"client_secret"`
	}
	if resp.StatusCode != 201 || json.NewDecoder(resp.Body).Decode(&created) != nil || created.ID == "" || created.Secret == "" {
		t.Fatalf("클라이언트 생성 응답 %d", resp.StatusCode)
	}
	return created.ID, created.Secret
}

// verifyRS256은 token의 RS256 서명을 keys 중 kid가 같은 RSA 키로 검증하고 payload를 out에 읽는다.
func verifyRS256(token string, keys []map[string]any, out any) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return errors.New("JWT 형식이 아님: " + token)
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeSegment(parts[0], &header); err != nil || header.Alg != "RS256" || header.Kid == "" {
		return errors.New("헤더 " + parts[0])
	}
	var key map[string]any
	for _, k := range keys {
		if k["kid"] == header.Kid {
			key = k
		}
	}
	if key == nil || key["kty"] != "RSA" {
		return errors.New("게시된 키에 kid " + header.Kid + "의 RSA 키가 없음")
	}
	n, errN := base64.RawURLEncoding.DecodeString(key["n"].(string))
	e, errE := base64.RawURLEncoding.DecodeString(key["e"].(string))
	signature, errS := base64.RawURLEncoding.DecodeString(parts[2])
	if err := errors.Join(errN, errE, errS); err != nil {
		return err
	}
	public := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(public, crypto.SHA256, digest[:], signature); err != nil {
		return err
	}
	return decodeSegment(parts[1], out)
}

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

func TestEnvoyWithHydraAccessToken(t *testing.T) {
	startHydraPolicy(t)
	waitForEnvoy(t, "/health/ready")

	t.Run("client_credentials로 받은 액세스 토큰은 jwks_uri에 게시된 키로 서명된 JWT이고 iss는 issuer다", func(t *testing.T) {
		id, secret := newCredentialsClient(t)
		form := url.Values{"grant_type": {"client_credentials"}, "client_id": {id}, "client_secret": {secret}}.Encode()
		resp := send(t, "POST", "/oauth2/token", http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, form)
		var token struct {
			AccessToken string `json:"access_token"`
		}
		if resp.err != nil || resp.status != 200 || json.Unmarshal([]byte(resp.body), &token) != nil {
			t.Fatalf("토큰 응답: %+v", resp)
		}
		issuer, keys := discovery(t)
		var claims struct {
			Iss      string `json:"iss"`
			ClientID string `json:"client_id"`
		}
		if err := verifyRS256(token.AccessToken, keys, &claims); err != nil {
			t.Fatal(err)
		}
		if claims.Iss != issuer || claims.ClientID != id {
			t.Fatalf("iss %q(issuer %q), client_id %q(클라이언트 %q)", claims.Iss, issuer, claims.ClientID, id)
		}
	})
}
