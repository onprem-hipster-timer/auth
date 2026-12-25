//go:build integration

package integration

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// escapedSlashes는 슬래시와 역슬래시를 퍼센트 인코딩한 표기다.
var escapedSlashes = []string{"%2F", "%2f", "%5C", "%5c"}

// requireRefusedPath는 resp가 퍼센트 인코딩한 슬래시가 있는 경로에 Envoy가 하는 응답(본문 없는 400)인지 확인한다. policy 서비스,
// Kratos, Hydra의 400은 본문이 있다.
func requireRefusedPath(t *testing.T, resp reply) {
	t.Helper()
	require.NoError(t, resp.err)
	require.Equal(t, 400, resp.status, "응답 %+v", resp)
	require.Empty(t, resp.body)
	require.Empty(t, resp.header.Get("Location"))
}

// outcome은 요청 하나의 응답과 policy 서비스가 받은 스트림 수, Kratos·Hydra·인가 서비스가 받은 "메서드 경로"다.
type outcome struct {
	status                 int
	body                   string
	streams                int64
	kratos, hydra, consent []string
}

func (env *policyEnv) outcome(t *testing.T, method, path string) outcome {
	t.Helper()
	before := env.processStreams.Load()
	resp := do(t, method, path, "", "")
	lines := func(requests []received) (out []string) {
		for _, r := range requests {
			out = append(out, r.method+" "+r.uri)
		}
		return out
	}
	return outcome{
		resp.status, resp.body, env.processStreams.Load() - before,
		lines(env.kratos.take()), lines(env.hydra.take()), lines(env.consent.take()),
	}
}

func TestEnvoyWithPolicyEscapedSlashes(t *testing.T) {
	env := startPolicy(t)

	for _, r := range []struct{ method, path string }{
		{"GET", "/oauth2/auth{}"},
		{"GET", "/oauth2{}auth?client_id=c"},
		{"POST", "/oauth2/token{}"},
		{"GET", "/.well-known/openid-configuration{}"},
		{"GET", "/.well-known{}oauth-authorization-server"},
		{"GET", "/identity{}x"},
		{"GET", "/identity/sessions/whoami{}"},
		{"POST", "/identity/self-service/login{}?flow=a"},
		{"POST", "/identity/self-service{}settings?flow=a"},
		{"GET", "/identity/admin/identities{}x"},
		{"GET", "/consent{}request"},
		{"GET", "/health/ready{}"},
	} {
		for _, escaped := range escapedSlashes {
			path := strings.Replace(r.path, "{}", escaped, 1)
			t.Run(r.method+" "+path+" 요청은 Envoy가 본문 없는 400으로 응답하고 policy 서비스, Kratos, Hydra, 인가 서비스에 닿지 않는다", func(t *testing.T) {
				require.Equal(t, outcome{status: 400}, env.outcome(t, r.method, path))
			})
		}
	}
}

func TestEnvoyWithPolicyPathSpellings(t *testing.T) {
	env := startPolicy(t)

	for _, r := range []struct{ method, path, normal string }{
		{"GET", "//oauth2/auth?x=1", "/oauth2/auth?x=1"},
		{"GET", "/oauth2//auth", "/oauth2/auth"},
		{"GET", "/oauth2/auth//", "/oauth2/auth/"},
		{"POST", "/oauth2///token", "/oauth2/token"},
		{"POST", "/oauth2/revoke//", "/oauth2/revoke/"},
		{"GET", "//.well-known/openid-configuration", "/.well-known/openid-configuration"},
		{"POST", "/identity//self-service/login?x=1", "/identity/self-service/login?x=1"},
		{"GET", "/identity//sessions//whoami", "/identity/sessions/whoami"},
		{"GET", "/identity//admin/identities", "/identity/admin/identities"},
		{"GET", "//consent//request", "/consent/request"},
		{"GET", "/oauth2/./auth", "/oauth2/auth"},
		{"GET", "/a/../oauth2/auth", "/oauth2/auth"},
		{"GET", "/oauth2/aut%68", "/oauth2/auth"},
	} {
		t.Run(r.method+" "+r.path+" 요청은 "+r.normal+" 요청과 같은 곳에 같은 경로로 닿고 응답이 같다", func(t *testing.T) {
			want := env.outcome(t, r.method, r.normal)
			require.Equal(t, want, env.outcome(t, r.method, r.path))
		})
	}
	t.Run("/oauth2/auth와 같게 처리하는 요청은 policy 서비스를 한 번 거쳐 Hydra에 닿는다", func(t *testing.T) {
		got := env.outcome(t, "GET", "/oauth2//auth")
		require.Equal(t, int64(1), got.streams)
		require.Equal(t, []string{"GET /oauth2/auth"}, got.hydra)
	})
	t.Run("/oauth2/revoke//는 policy 서비스를 거치지 않고 /oauth2/revoke/로 Hydra에 닿는다", func(t *testing.T) {
		got := env.outcome(t, "POST", "/oauth2/revoke//")
		require.Zero(t, got.streams)
		require.Equal(t, []string{"POST /oauth2/revoke/"}, got.hydra)
	})

	for _, query := range []string{
		"client_id=https%3A%2F%2Fapp.example%2Fclient.json&redirect_uri=https%3a%2f%2fapp.example%2fcallback",
		"redirect_uri=https://app.example//callback&x=%5C%5c&y=/../a/./b",
	} {
		t.Run("쿼리 문자열 "+query+"는 받은 그대로 Hydra에 닿는다", func(t *testing.T) {
			got := env.outcome(t, "GET", "/oauth2/auth?"+query)
			require.Equal(t, 200, got.status)
			require.Equal(t, []string{"GET /oauth2/auth?" + query}, got.hydra)
		})
	}
}
