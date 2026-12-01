//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvoyWithPolicyHeaders(t *testing.T) {
	env := startPolicy(t)

	t.Run("Kratos로 가는 요청은 X-Forwarded-Proto를 연결의 스킴으로 바꾸고 x-envoy-* 헤더와 클라이언트 주소 헤더를 지운 뒤 True-Client-Ip에 X-Client-Ip의 주소를 넣어 Kratos 주소의 Host로 전달한다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/sessions/whoami", http.Header{
			"X-Session-Token":          {"ory_st_abc"},
			"Authorization":            {"Bearer ory_st_abc"},
			"Accept":                   {"application/json"},
			"X-Forwarded-Host":         {"api.example.com"},
			"X-Forwarded-Proto":        {"https"},
			"X-Client-Ip":              {"203.0.113.7"},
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
			"X-Forwarded-Proto": "http", "X-Client-Ip": "203.0.113.7", "X-Origin-Verify": "secret",
			"User-Agent": "test", "Cookie": "ory_kratos_session=s1", "X-Turnstile-Token": "t1", "True-Client-Ip": "203.0.113.7",
		} {
			if v := got[0].header.Values(name); assert.Len(t, v, 1, name) {
				assert.Equal(t, want, v[0], name)
			}
		}
		for _, name := range []string{
			"X-Envoy-Original-Path", "X-Envoy-External-Address", "X-Forwarded-For", "X-Real-Ip", "Cf-Connecting-Ip", "Cf-Ipcity", "Cf-Ipcountry",
		} {
			assert.NotContains(t, got[0].header, name)
		}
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

	t.Run("Hydra로 가는 요청은 클라이언트 주소 헤더만 지우고 True-Client-Ip에 연결한 쪽 주소를 넣어 넘긴다", func(t *testing.T) {
		send(t, "POST", "/oauth2/token", http.Header{
			"Cookie": {"c=1"}, "Authorization": {"Basic YTpi"}, "X-Real-Ip": {"203.0.113.11"}, "True-Client-Ip": {"203.0.113.10"},
			"X-Client-Ip": nil,
		}, "grant_type=x")
		got := env.hydra.take()
		t.Logf("Hydra가 받은 요청: %+v", got)
		require.Len(t, got, 1, "Hydra가 받은 요청")
		require.Equal(t, "c=1", got[0].header.Get("Cookie"), "Hydra가 받은 요청: %+v", got)
		require.Equal(t, "Basic YTpi", got[0].header.Get("Authorization"), "Hydra가 받은 요청: %+v", got)
		require.Empty(t, got[0].header.Values("X-Real-Ip"), "Hydra가 받은 요청: %+v", got)
		require.Equal(t, []string{"127.0.0.1"}, got[0].header.Values("True-Client-Ip"), "Hydra가 받은 요청: %+v", got)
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
