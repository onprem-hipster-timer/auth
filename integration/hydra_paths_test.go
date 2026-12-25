//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// hydraStatus는 Envoy를 거치지 않고 Hydra에 본문 없이 요청한 응답의 상태다.
func hydraStatus(t *testing.T, method, path string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, hydraURL+path, nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	return resp.StatusCode
}

func TestEnvoyWithHydraPaths(t *testing.T) {
	startHydraPolicy(t)
	waitForHydra(t)

	for _, r := range []struct{ method, path string }{
		{"GET", "/oauth2/auth"},
		{"POST", "/oauth2/auth"},
		{"GET", "/oauth2/auth/"},
		{"POST", "/oauth2/token"},
		{"OPTIONS", "/oauth2/token"},
		{"POST", "/oauth2/token/"},
		{"POST", "/oauth2/revoke"},
		{"OPTIONS", "/oauth2/revoke"},
		{"GET", "/oauth2/sessions/logout"},
		{"POST", "/oauth2/sessions/logout"},
		{"GET", "/userinfo"},
		{"POST", "/userinfo"},
		{"OPTIONS", "/userinfo"},
		{"GET", "/userinfo/"},
		{"GET", "/.well-known/jwks.json"},
		{"OPTIONS", "/.well-known/jwks.json"},
		{"GET", "/.well-known/openid-configuration"},
		{"OPTIONS", "/.well-known/openid-configuration"},
		{"GET", "/.well-known/oauth-authorization-server"},
		{"OPTIONS", "/.well-known/oauth-authorization-server"},
		{"GET", "/oauth2/fallbacks/error?error=invalid_request"},
	} {
		t.Run(r.method+" "+r.path+" 요청의 응답 상태는 Hydra에 바로 요청했을 때와 같고 404가 아니다", func(t *testing.T) {
			resp := send(t, r.method, r.path, nil, "")
			require.NoError(t, resp.err)
			require.NotEqual(t, 404, resp.status, "응답 %+v", resp)
			require.Equal(t, hydraStatus(t, r.method, r.path), resp.status, "응답 %+v", resp)
		})
	}
	for _, r := range notForwarded {
		t.Run(r.method+" "+r.path+" 요청은 Envoy가 본문 없는 404로 응답한다", func(t *testing.T) {
			resp := send(t, r.method, r.path, nil, "")
			require.NoError(t, resp.err)
			require.Equal(t, 404, resp.status, "응답 %+v", resp)
			require.Empty(t, resp.body)
		})
	}
}

func TestEnvoyWithHydraDiscoveryAddresses(t *testing.T) {
	startHydraPolicy(t)
	waitForHydra(t)

	for _, path := range layout.DiscoveryPaths {
		resp := send(t, "GET", path, nil, "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		var document map[string]any
		require.NoError(t, json.Unmarshal([]byte(resp.body), &document))
		addresses := map[string]string{}
		for name, value := range document {
			if strings.HasSuffix(name, "_endpoint") || name == "jwks_uri" {
				addresses[name], _ = value.(string)
			}
		}
		t.Run(path+"가 알리는 주소는 Envoy가 Hydra로 전달하는 엔드포인트 여섯뿐이다", func(t *testing.T) {
			require.Equal(t, map[string]string{
				"authorization_endpoint": envoyURL + "/oauth2/auth",
				"token_endpoint":         envoyURL + "/oauth2/token",
				"revocation_endpoint":    envoyURL + "/oauth2/revoke",
				"end_session_endpoint":   envoyURL + "/oauth2/sessions/logout",
				"userinfo_endpoint":      envoyURL + "/userinfo",
				"jwks_uri":               envoyURL + "/.well-known/jwks.json",
			}, addresses)
			for _, name := range []string{
				"device_authorization_endpoint", "credentials_endpoint_draft_00", "credentials_supported_draft_00", "registration_endpoint",
			} {
				require.NotContains(t, document, name)
			}
		})
		for name, address := range addresses {
			t.Run(path+"의 "+name+" 주소로 요청하면 Hydra가 응답한다", func(t *testing.T) {
				endpoint := strings.TrimPrefix(address, envoyURL)
				got := send(t, "GET", endpoint, nil, "")
				require.NoError(t, got.err)
				require.Equal(t, hydraStatus(t, "GET", endpoint), got.status, "응답 %+v", got)
				// Hydra는 POST만 받는 엔드포인트의 GET에 본문이 있는 404로, Envoy는 전달하지 않는 경로에 본문 없는 404로 답한다
				require.False(t, got.status == 404 && got.body == "", "응답 %+v", got)
			})
		}
	}
}
