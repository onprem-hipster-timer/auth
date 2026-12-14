//go:build integration

package integration

import (
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// forwardedFor는 Envoy가 X-Forwarded-For 끝에 주소 하나를 덧붙인 값인지 검사하고 덧붙이기 전 값을 돌려준다.
func forwardedFor(t *testing.T, header http.Header) string {
	t.Helper()
	values := header.Values("X-Forwarded-For")
	require.Len(t, values, 1, "X-Forwarded-For: %v", values)
	i := strings.LastIndex(values[0], ",")
	require.Positive(t, i, "X-Forwarded-For: %s", values[0])
	require.NotNil(t, net.ParseIP(strings.TrimSpace(values[0][i+1:])), "X-Forwarded-For: %s", values[0])
	return values[0][:i]
}

func TestEnvoyWithPolicyHeaders(t *testing.T) {
	env := startPolicy(t)

	t.Run("Kratos로 가는 요청은 Envoy가 X-Request-Id를 바꾸고 x-envoy-* 헤더를 다시 쓰고 X-Forwarded-For에 주소를 덧붙이며 나머지 헤더는 그대로 Kratos 주소의 Host로 전달한다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/sessions/whoami", http.Header{
			"X-Session-Token":          {"ory_st_abc"},
			"Authorization":            {"Bearer ory_st_abc"},
			"Accept":                   {"application/json"},
			"X-Forwarded-Host":         {"api.example.com"},
			"X-Forwarded-Proto":        {"https"},
			"X-Forwarded-For":          {"198.51.100.6, 203.0.113.7"},
			"Cookie":                   {"ory_kratos_session=s1"},
			"X-Origin-Verify":          {"secret"},
			"X-Turnstile-Token":        {"t1"},
			"True-Client-Ip":           {"203.0.113.10"},
			"X-Real-Ip":                {"203.0.113.11"},
			"Cf-Connecting-Ip":         {"203.0.113.12"},
			"Cf-Ipcity":                {"c"},
			"Cf-Ipcountry":             {"k"},
			"X-Envoy-Original-Path":    {"/x"},
			"X-Envoy-External-Address": {"203.0.113.13"},
			"X-Request-Id":             {"client-request-id"},
			"User-Agent":               {"test"},
		}, "")
		got := env.kratos.take()
		t.Logf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		require.Equal(t, 200, resp.status, "Kratos가 받은 요청: %+v", got)
		require.Len(t, got, 1, "Kratos가 받은 요청")
		require.Equal(t, "127.0.0.1:4433", got[0].host, "Kratos가 받은 요청: %+v", got)
		for name, want := range map[string]string{
			"X-Session-Token": "ory_st_abc", "Authorization": "Bearer ory_st_abc", "Accept": "application/json", "X-Forwarded-Host": "api.example.com",
			"X-Forwarded-Proto": "https", "X-Origin-Verify": "secret", "User-Agent": "test", "Cookie": "ory_kratos_session=s1",
			"X-Turnstile-Token": "t1", "True-Client-Ip": "203.0.113.10", "X-Real-Ip": "203.0.113.11", "Cf-Connecting-Ip": "203.0.113.12",
			"Cf-Ipcity": "c", "Cf-Ipcountry": "k", "X-Envoy-External-Address": "203.0.113.7",
		} {
			if v := got[0].header.Values(name); assert.Len(t, v, 1, name) {
				assert.Equal(t, want, v[0], name)
			}
		}
		assert.Equal(t, "198.51.100.6, 203.0.113.7", forwardedFor(t, got[0].header))
		assert.NotContains(t, got[0].header, "X-Envoy-Original-Path")
		assert.Len(t, got[0].header.Values("X-Request-Id"), 1)
		assert.NotEqual(t, "client-request-id", got[0].header.Get("X-Request-Id"))
	})

	t.Run("X-Forwarded-Proto 없이 보낸 요청은 Envoy가 붙인 X-Forwarded-Proto: http로 Kratos에 전달된다", func(t *testing.T) {
		send(t, "GET", "/identity/sessions/whoami", http.Header{}, "")
		got := env.kratos.take()
		t.Logf("Kratos가 받은 요청: %+v", got)
		require.Len(t, got, 1, "Kratos가 받은 요청")
		require.Equal(t, []string{"http"}, got[0].header.Values("X-Forwarded-Proto"), "Kratos가 받은 요청: %+v", got)
	})
}

func TestEnvoyWithPolicyHydraHeaders(t *testing.T) {
	env := startPolicy(t)

	t.Run("Hydra로 가는 요청은 X-Forwarded-For에 Envoy가 덧붙인 주소 말고는 클라이언트 주소 헤더를 그대로 넘긴다", func(t *testing.T) {
		send(t, "POST", "/oauth2/token", http.Header{
			"Cookie": {"c=1"}, "Authorization": {"Basic YTpi"}, "X-Real-Ip": {"203.0.113.11"}, "True-Client-Ip": {"203.0.113.10"},
		}, "grant_type=x")
		got := env.hydra.take()
		t.Logf("Hydra가 받은 요청: %+v", got)
		require.Len(t, got, 1, "Hydra가 받은 요청")
		require.Equal(t, "c=1", got[0].header.Get("Cookie"), "Hydra가 받은 요청: %+v", got)
		require.Equal(t, "Basic YTpi", got[0].header.Get("Authorization"), "Hydra가 받은 요청: %+v", got)
		require.Equal(t, []string{"203.0.113.11"}, got[0].header.Values("X-Real-Ip"), "Hydra가 받은 요청: %+v", got)
		require.Equal(t, []string{"203.0.113.10"}, got[0].header.Values("True-Client-Ip"), "Hydra가 받은 요청: %+v", got)
		require.Equal(t, testAddress(t), forwardedFor(t, got[0].header), "Hydra가 받은 요청: %+v", got)
	})
}

func TestEnvoyWithPolicyConsentHeaders(t *testing.T) {
	env := startPolicy(t)

	t.Run("인가 서비스로 가는 요청의 X-Envoy-External-Address는 받은 값 대신 Envoy가 정한 클라이언트 주소다", func(t *testing.T) {
		send(t, "DELETE", "/consent/approvals", http.Header{
			"X-Forwarded-For": {"198.51.100.6, 203.0.113.7"}, "X-Envoy-External-Address": {"203.0.113.13"},
		}, "")
		got := env.consent.take()
		t.Logf("인가 서비스가 받은 요청: %+v", got)
		require.Len(t, got, 1, "인가 서비스가 받은 요청")
		require.Equal(t, []string{"203.0.113.7"}, got[0].header.Values("X-Envoy-External-Address"), "인가 서비스가 받은 요청: %+v", got)
	})
}

func TestEnvoyWithPolicySettingsAuthorization(t *testing.T) {
	env := startPolicy(t)

	for _, c := range []struct {
		method, path string
		removed      bool
	}{
		{"POST", "/identity/self-service/settings?flow=a", true},
		{"PUT", "/identity/Self-Service/Settings/?flow=a", true},
		{"POST", "/identity/self-service/settings//", true},
		{"GET", "/identity/self-service/settings?flow=a", false},
		{"POST", "/identity/self-service/settings/api", false},
		{"POST", "/identity/self-service/login?flow=a", false},
	} {
		name := map[bool]string{true: "제거하고", false: "유지하고"}[c.removed]
		t.Run(c.method+" "+c.path+" 요청은 Authorization을 "+name+" Kratos에 전달한다", func(t *testing.T) {
			resp := send(t, c.method, c.path, http.Header{
				"Content-Type": {"application/json"}, "X-Session-Token": {"recovery"}, "Authorization": {"Bearer other"},
			}, `{"method":"password","password":"New-Pass-123"}`)
			got := env.kratos.take()
			last := got[len(got)-1]
			t.Logf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
			require.Equal(t, 200, resp.status, "Kratos가 받은 요청: %+v", got)
			require.Equal(t, c.method, last.method, "Kratos가 받은 요청: %+v", got)
			require.Equal(t, c.removed, last.header.Get("Authorization") == "", "Authorization 제거 여부, Kratos가 받은 요청: %+v", got)
		})
	}
}

func TestEnvoyWithPolicyResponses(t *testing.T) {
	env := startPolicy(t)

	t.Run("Kratos 응답의 Set-Cookie는 모두 그대로 클라이언트에 간다", func(t *testing.T) {
		resp := do(t, "GET", "/identity/cookie", "", "")
		env.kratos.take()
		got := resp.header.Values("Set-Cookie")
		require.Equal(t, 200, resp.status, "응답 %v", resp.header)
		require.Len(t, got, 2, "응답 %v", resp.header)
		require.Equal(t, "a=1; Path=/; HttpOnly", got[0], "응답 %v", resp.header)
		require.Equal(t, "b=2; Path=/", got[1], "응답 %v", resp.header)
	})

	t.Run("Kratos의 303 응답은 따라가지 않고 Location과 함께 그대로 돌려준다", func(t *testing.T) {
		resp := do(t, "GET", "/identity/redirect", "", "")
		got := env.kratos.take()
		require.Equal(t, 303, resp.status, "응답 %v, Kratos가 받은 요청: %+v", resp.header, got)
		require.Equal(t, "https://app.example.com/login?flow=f1", resp.header.Get("Location"))
		require.Len(t, got, 1, "Kratos가 받은 요청")
	})
}
