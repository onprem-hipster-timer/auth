//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvoyWithPolicyRoutes(t *testing.T) {
	env := startPolicy(t)

	routes := []struct {
		path     string
		toKratos bool
		received string
	}{
		{"/identity/x", true, "/x"},
		{"/identity/", true, "/"},
		{"/identity/identity/x", true, "/identity/x"},
		{"/identity/x?next=/identity/y", true, "/x?next=/identity/y"},
		{"/x", false, "/x"},
		{"/identity", false, "/identity"},
		{"/Identity/x", false, "/Identity/x"},
		{"/identity%2Fx", false, "/identity%2Fx"},
		{"/x?next=/identity/y", false, "/x?next=/identity/y"},
		{"/.well-known/anything", false, "/.well-known/anything"},
		{"/health/ready", false, "/health/ready"},
		{"/identity/../oauth2/token", false, "/oauth2/token"},
		{"/a/../identity/x", true, "/x"},
	}
	for _, r := range routes {
		name := map[bool]string{true: "Kratos에만", false: "Hydra에만"}[r.toKratos]
		t.Run(r.path+" GET은 "+name+" "+r.received+"로 닿는다", func(t *testing.T) {
			do(t, "GET", r.path, "", "")
			atHydra, atKratos := env.hydra.take(), env.kratos.take()
			reached, missed := atHydra, atKratos
			if r.toKratos {
				reached, missed = atKratos, atHydra
			}
			require.Len(t, reached, 1, "Hydra가 받은 요청: %+v, Kratos가 받은 요청: %+v", atHydra, atKratos)
			require.Equal(t, r.received, reached[0].uri, "Hydra가 받은 요청: %+v, Kratos가 받은 요청: %+v", atHydra, atKratos)
			require.Empty(t, missed, "Hydra가 받은 요청: %+v, Kratos가 받은 요청: %+v", atHydra, atKratos)
		})
	}

	t.Run("Envoy가 정규화하면 접두사 아래가 되는 /a/../identity/self-service/login 제출은 policy가 검사해 400으로 거절한다", func(t *testing.T) {
		resp := do(t, "POST", "/a/../identity/self-service/login?x=1", "application/x-www-form-urlencoded", "")
		got := env.kratos.take()
		require.Equal(t, 400, resp.status, "응답 %+v, Kratos가 받은 요청: %+v", resp, got)
		require.Empty(t, got, "Kratos가 받은 요청")
	})
}

func TestEnvoyWithPolicyCheckedKratosRequests(t *testing.T) {
	env := startPolicy(t)

	for _, r := range []struct {
		method, path string
		checked      bool
	}{
		{"GET", "/identity/self-service/login?flow=a", true},
		{"GET", "/identity/Self-Service/LOGIN/?flow=a", true},
		{"GET", "/identity/self-service/%6cogin?flow=a", true},
		{"GET", "/identity/self-service/settings//", true},
		{"GET", "/identity/self-service/verification?flow=a&code=b", true},
		{"HEAD", "/identity/self-service/registration", true},
		{"OPTIONS", "/identity/self-service/recovery", true},
		{"POST", "/identity/sessions/whoami", true},
		{"PUT", "/identity/x", true},
		{"PATCH", "/identity/x", true},
		{"DELETE", "/identity/sessions/x", true},
		{"GET", "/identity/sessions/whoami", false},
		{"HEAD", "/identity/sessions/whoami", false},
		{"OPTIONS", "/identity/x", false},
		{"GET", "/identity/self-service/login/browser", false},
		{"GET", "/identity/self-service/login/flows?id=a", false},
		{"GET", "/identity/self-service/loginx", false},
		{"GET", "/identity/identity/self-service/login", false},
	} {
		name := map[bool]string{true: "policy 서비스가 검사한다", false: "policy 서비스를 거치지 않고 Kratos에 닿는다"}[r.checked]
		t.Run(r.method+" "+r.path+" 요청은 "+name, func(t *testing.T) {
			before := env.processStreams.Load()
			resp := do(t, r.method, r.path, "", "")
			streams, got := env.processStreams.Load()-before, env.kratos.take()
			reached := resp.status == 200 && len(got) == 1
			if r.checked {
				require.Equal(t, int64(1), streams, "policy 서비스가 받은 스트림 수, 응답 %d %s", resp.status, resp.body)
			} else {
				require.Zero(t, streams, "policy 서비스가 받은 스트림 수, 응답 %d %s", resp.status, resp.body)
				require.True(t, reached, "응답 %d %s, Kratos가 받은 요청 %+v", resp.status, resp.body, got)
			}
		})
	}
}

func TestEnvoyWithPolicyConsentRoutes(t *testing.T) {
	env := startPolicy(t)

	for _, r := range []struct {
		path      string
		toConsent bool
	}{
		{"/consent?consent_challenge=c", true},
		{"/consent/request?consent_challenge=c", true},
		{"/a/../consent", true},
		{"/consents", false},
		{"/Consent", false},
		{"/x?next=/consent", false},
	} {
		name := map[bool]string{true: "승인 서비스에만", false: "Hydra에만"}[r.toConsent]
		t.Run(r.path+" GET은 "+name+" 경로 그대로 닿는다", func(t *testing.T) {
			do(t, "GET", r.path, "", "")
			atHydra, atConsent, atKratos := env.hydra.take(), env.consent.take(), env.kratos.take()
			reached, missed := atHydra, atConsent
			if r.toConsent {
				reached, missed = atConsent, atHydra
			}
			require.Len(t, reached, 1, "Hydra가 받은 요청: %+v, 승인 서비스가 받은 요청: %+v", atHydra, atConsent)
			require.Equal(t, strings.Replace(r.path, "/a/..", "", 1), reached[0].uri, "Hydra가 받은 요청: %+v, 승인 서비스가 받은 요청: %+v", atHydra, atConsent)
			require.Empty(t, missed, "Hydra가 받은 요청: %+v, 승인 서비스가 받은 요청: %+v", atHydra, atConsent)
			require.Empty(t, atKratos, "Kratos가 받은 요청")
		})
	}
}

func TestEnvoyWithPolicyAdminPrefix(t *testing.T) {
	env := startPolicy(t)

	for _, r := range []struct{ method, path string }{
		{"GET", "/identity/admin/identities"},
		{"POST", "/identity/admin/identities"},
		{"DELETE", "/identity/admin/identities/x"},
		{"DELETE", "/identity/admin/identities/x/sessions"},
		{"GET", "/identity/admin/courier/messages"},
		{"GET", "/identity/Admin/identities"},
		{"GET", "/identity/ADMIN/identities?page_size=1"},
		{"GET", "/identity/x/../admin/identities"},
	} {
		t.Run(r.method+" "+r.path+" 요청은 Envoy가 404로 응답하고 policy 서비스를 호출하지 않으며 Kratos와 Hydra로 전달하지 않는다", func(t *testing.T) {
			before := env.processStreams.Load()
			resp := do(t, r.method, r.path, "application/json", "{}")
			kratos, hydra := env.kratos.take(), env.hydra.take()
			require.Equal(t, 404, resp.status, "응답 %+v, Kratos가 받은 요청: %+v, Hydra가 받은 요청: %+v", resp, kratos, hydra)
			require.Empty(t, resp.body)
			require.Equal(t, before, env.processStreams.Load(), "policy 서비스가 받은 스트림 수")
			require.Empty(t, kratos, "Kratos가 받은 요청")
			require.Empty(t, hydra, "Hydra가 받은 요청")
		})
	}
}

func TestEnvoyWithPolicyHeaders(t *testing.T) {
	env := startPolicy(t)

	t.Run("Kratos로 가는 요청은 X-Turnstile-Token, 클라이언트 주소 헤더를 제거하고 나머지는 Kratos 주소의 Host로 전달한다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/sessions/whoami", http.Header{
			"X-Session-Token":       {"ory_st_abc"},
			"Authorization":         {"Bearer ory_st_abc"},
			"Accept":                {"application/json"},
			"X-Forwarded-Host":      {"api.example.com"},
			"X-Forwarded-Proto":     {"https"},
			"X-Client-Ip":           {"203.0.113.7"},
			"Cookie":                {"ory_kratos_session=s1"},
			"X-Origin-Verify":       {"secret"},
			"X-Turnstile-Token":     {"t1"},
			"X-Forwarded-For":       {"203.0.113.9"},
			"True-Client-Ip":        {"203.0.113.10"},
			"X-Real-Ip":             {"203.0.113.11"},
			"Cf-Connecting-Ip":      {"203.0.113.12"},
			"Cf-Ipcity":             {"c"},
			"Cf-Ipcountry":          {"k"},
			"X-Envoy-Original-Path": {"/x"},
			"User-Agent":            {"test"},
		}, "")
		got := env.kratos.take()
		t.Logf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		require.Equal(t, 200, resp.status, "Kratos가 받은 요청: %+v", got)
		require.Len(t, got, 1, "Kratos가 받은 요청")
		require.Equal(t, "127.0.0.1:4433", got[0].host, "Kratos가 받은 요청: %+v", got)
		for _, name := range []string{"X-Turnstile-Token", "X-Forwarded-For", "True-Client-Ip", "X-Real-Ip", "Cf-Connecting-Ip", "Cf-Ipcity", "Cf-Ipcountry"} {
			assert.NotContains(t, got[0].header, name, "%s가 전달됨", name)
		}
		for name, want := range map[string]string{
			"X-Session-Token": "ory_st_abc", "Authorization": "Bearer ory_st_abc", "Accept": "application/json", "X-Forwarded-Host": "api.example.com",
			"X-Forwarded-Proto": "https", "X-Client-Ip": "203.0.113.7", "X-Origin-Verify": "secret",
			"User-Agent": "test", "X-Envoy-Original-Path": "/x", "Cookie": "ory_kratos_session=s1",
		} {
			if v := got[0].header.Values(name); assert.Len(t, v, 1, name) {
				assert.Equal(t, want, v[0], name)
			}
		}
	})

	t.Run("X-Forwarded-Proto 없이 보낸 요청은 Envoy가 붙인 X-Forwarded-Proto: http로 Kratos에 전달된다", func(t *testing.T) {
		send(t, "GET", "/identity/sessions/whoami", http.Header{}, "")
		got := env.kratos.take()
		t.Logf("Kratos가 받은 요청: %+v", got)
		require.Len(t, got, 1, "Kratos가 받은 요청")
		require.Equal(t, []string{"http"}, got[0].header.Values("X-Forwarded-Proto"), "Kratos가 받은 요청: %+v", got)
	})

	t.Run("Hydra로 가는 요청은 헤더를 지우지 않고 넘긴다", func(t *testing.T) {
		send(t, "POST", "/oauth2/token", http.Header{"Cookie": {"c=1"}, "Authorization": {"Basic YTpi"}}, "grant_type=x")
		got := env.hydra.take()
		t.Logf("Hydra가 받은 요청: %+v", got)
		require.Len(t, got, 1, "Hydra가 받은 요청")
		require.Equal(t, "c=1", got[0].header.Get("Cookie"), "Hydra가 받은 요청: %+v", got)
		require.Equal(t, "Basic YTpi", got[0].header.Get("Authorization"), "Hydra가 받은 요청: %+v", got)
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
