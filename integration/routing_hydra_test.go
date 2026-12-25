//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// notForwarded는 공개 리스너가 전달하지 않는 요청이다. Hydra가 처리하는 경로와 Hydra에 없는 경로를 모두 담는다.
var notForwarded = []struct{ method, path string }{
	{"POST", "/oauth2/device/auth"},
	{"GET", "/oauth2/device/verify?user_code=x"},
	{"GET", "/oauth2/fallbacks/device"},
	{"GET", "/oauth2/fallbacks/device/done"},
	{"GET", "/oauth2/fallbacks/login"},
	{"GET", "/oauth2/fallbacks/consent"},
	{"GET", "/oauth2/fallbacks/logout"},
	{"GET", "/oauth2/fallbacks/logout/callback"},
	{"POST", "/oauth2/register"},
	{"GET", "/oauth2/register/client-1"},
	{"PUT", "/oauth2/register/client-1"},
	{"DELETE", "/oauth2/register/client-1"},
	{"POST", "/credentials"},
	{"OPTIONS", "/credentials"},
	{"GET", "/version"},
	{"POST", "/oauth2/par"},
	{"POST", "/oauth2/introspect"},
	{"GET", "/admin/clients"},
	{"GET", "/"},
	{"GET", "/?x=1"},
	{"GET", "//"},
	{"GET", "///"},
	{"GET", "/x"},
	{"GET", "/x?next=/oauth2/auth"},
	{"GET", "/identity"},
	{"GET", "/Identity/x"},
	{"GET", "/consents"},
	{"GET", "/Consent"},
	{"GET", "/health/alive/"},
	{"GET", "/health/ready/"},
	{"GET", "/.well-known/anything"},
	{"GET", "/.well-known/jwks.jsonx"},
	{"GET", "/.well-known/jwksxjson"},
	{"GET", "/oauth2/auth/x"},
	{"GET", "/OAUTH2/AUTH"},
	{"POST", "/oauth2/tokens"},
	{"GET", "/x/userinfo"},
	{"GET", "/userinfo/x"},
	{"GET", "/oauth2/auth/../device/verify"},
	{"GET", "/oauth2"},
	{"GET", "/oauth2/"},
	{"GET", "/oauth2/sessions"},
	{"GET", "/oauth2/sessions/logout/x"},
	{"GET", "/oauth2/sessions/logout/callback"},
	{"POST", "/oauth2/token/x"},
	{"POST", "/oauth2/revoke/x"},
	{"POST", "/OAuth2/Revoke"},
	{"POST", "/oauth2/revoke;x"},
	{"POST", "/oauth2/revoke%20"},
	{"GET", "/oauth2/fallbacks"},
	{"GET", "/oauth2/fallbacks/"},
	{"GET", "/oauth2/fallbacks/error/x"},
	{"GET", "/oauth2/fallbacks/errors"},
	{"GET", "/USERINFO"},
	{"GET", "/userinfo;x"},
	{"GET", "/.well-known/JWKS.json"},
	{"GET", "/.well-known/jwks.json/x"},
	{"GET", "/.well-known/openid-configuration/x"},
	{"GET", "/.well-known/oauth-authorization-server/x"},
	{"GET", "/.well-known"},
	{"GET", "/userinfo/../oauth2/register"},
	{"GET", "/oauth2/revoke/../../version"},
}

func TestEnvoyWithPolicyHydraPaths(t *testing.T) {
	env := startPolicy(t)

	for _, r := range []struct {
		path    string
		methods []string
		streams int64
	}{
		{"/oauth2/auth", []string{"GET", "POST"}, 1},
		{"/.well-known/openid-configuration", []string{"GET", "OPTIONS"}, 1},
		{"/.well-known/oauth-authorization-server", []string{"GET", "OPTIONS"}, 1},
		{"/oauth2/token", []string{"POST", "OPTIONS"}, 0},
		{"/oauth2/revoke", []string{"POST", "OPTIONS"}, 0},
		{"/oauth2/sessions/logout", []string{"GET", "POST"}, 0},
		{"/userinfo", []string{"GET", "POST", "OPTIONS"}, 0},
		{"/.well-known/jwks.json", []string{"GET", "OPTIONS"}, 0},
		{"/oauth2/fallbacks/error", []string{"GET"}, 0},
	} {
		for _, method := range r.methods {
			for _, path := range []string{r.path, r.path + "/", r.path + "?a=%2F&b=1"} {
				name := map[int64]string{0: "policy 서비스를 거치지 않고", 1: "policy 서비스를 한 번 거쳐"}[r.streams]
				t.Run(method+" "+path+" 요청은 "+name+" 경로 그대로 Hydra에만 닿는다", func(t *testing.T) {
					got := env.outcome(t, method, path)
					require.Equal(t, 200, got.status, "%+v", got)
					require.Equal(t, r.streams, got.streams, "policy 서비스가 받은 스트림 수, %+v", got)
					require.Equal(t, []string{method + " " + path}, got.hydra)
					require.Empty(t, got.kratos)
					require.Empty(t, got.consent)
				})
			}
		}
	}
}

func TestEnvoyWithPolicyNotForwarded(t *testing.T) {
	env := startPolicy(t)

	for _, r := range notForwarded {
		t.Run(r.method+" "+r.path+" 요청은 Envoy가 본문 없는 404로 응답하고 policy 서비스, Kratos, Hydra, 인가 서비스에 닿지 않는다", func(t *testing.T) {
			require.Equal(t, outcome{status: 404}, env.outcome(t, r.method, r.path))
		})
	}
}
