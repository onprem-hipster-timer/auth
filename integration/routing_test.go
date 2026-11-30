//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strings"
	"testing"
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
			if len(reached) != 1 || reached[0].uri != r.received || len(missed) != 0 {
				t.Fatalf("Hydra가 받은 요청: %+v, Kratos가 받은 요청: %+v", atHydra, atKratos)
			}
		})
	}

	t.Run("Envoy가 정규화하면 접두사 아래가 되는 /a/../identity/self-service/login 제출은 policy가 검사해 400으로 거절한다", func(t *testing.T) {
		resp := do(t, "POST", "/a/../identity/self-service/login?x=1", "application/x-www-form-urlencoded", "")
		if got := env.kratos.take(); resp.status != 400 || len(got) != 0 {
			t.Fatalf("응답 %+v, Kratos가 받은 요청: %+v", resp, got)
		}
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
			if r.checked && streams != 1 || !r.checked && (streams != 0 || !reached) {
				t.Fatalf("응답 %d %s, policy 서비스가 받은 스트림 %d개, Kratos가 받은 요청 %+v", resp.status, resp.body, streams, got)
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
			if len(reached) != 1 || reached[0].uri != strings.Replace(r.path, "/a/..", "", 1) || len(missed) != 0 || len(atKratos) != 0 {
				t.Fatalf("Hydra가 받은 요청: %+v, 승인 서비스가 받은 요청: %+v", atHydra, atConsent)
			}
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
			if resp.status != 404 || resp.body != "" || env.processStreams.Load() != before || len(kratos) != 0 || len(hydra) != 0 {
				t.Fatalf("응답 %+v, Kratos가 받은 요청: %+v, Hydra가 받은 요청: %+v", resp, kratos, hydra)
			}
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
		if resp.status != 200 || len(got) != 1 || got[0].host != "127.0.0.1:4433" {
			t.Fatalf("Kratos가 받은 요청이 다름: %+v", got)
		}
		for _, name := range []string{"X-Turnstile-Token", "X-Forwarded-For", "True-Client-Ip", "X-Real-Ip", "Cf-Connecting-Ip", "Cf-Ipcity", "Cf-Ipcountry"} {
			if v, ok := got[0].header[name]; ok {
				t.Errorf("%s가 전달됨: %q", name, v)
			}
		}
		for name, want := range map[string]string{
			"X-Session-Token": "ory_st_abc", "Authorization": "Bearer ory_st_abc", "Accept": "application/json", "X-Forwarded-Host": "api.example.com",
			"X-Forwarded-Proto": "https", "X-Client-Ip": "203.0.113.7", "X-Origin-Verify": "secret",
			"User-Agent": "test", "X-Envoy-Original-Path": "/x", "Cookie": "ory_kratos_session=s1",
		} {
			if v := got[0].header.Values(name); len(v) != 1 || v[0] != want {
				t.Errorf("%s: %q", name, v)
			}
		}
	})

	t.Run("X-Forwarded-Proto 없이 보낸 요청은 Envoy가 붙인 X-Forwarded-Proto: http로 Kratos에 전달된다", func(t *testing.T) {
		send(t, "GET", "/identity/sessions/whoami", http.Header{}, "")
		got := env.kratos.take()
		t.Logf("Kratos가 받은 요청: %+v", got)
		if len(got) != 1 || !slices.Equal(got[0].header.Values("X-Forwarded-Proto"), []string{"http"}) {
			t.Fatalf("Kratos가 받은 요청이 다름: %+v", got)
		}
	})

	t.Run("Hydra로 가는 요청은 헤더를 지우지 않고 넘긴다", func(t *testing.T) {
		send(t, "POST", "/oauth2/token", http.Header{"Cookie": {"c=1"}, "Authorization": {"Basic YTpi"}}, "grant_type=x")
		got := env.hydra.take()
		t.Logf("Hydra가 받은 요청: %+v", got)
		if len(got) != 1 || got[0].header.Get("Cookie") != "c=1" || got[0].header.Get("Authorization") != "Basic YTpi" {
			t.Fatalf("Hydra가 받은 요청이 다름: %+v", got)
		}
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
			if resp.status != 200 || last.method != c.method || (last.header.Get("Authorization") == "") != c.removed {
				t.Fatalf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
			}
		})
	}
}

func TestEnvoyWithPolicyResponses(t *testing.T) {
	env := startPolicy(t)

	t.Run("Kratos 응답의 Set-Cookie는 모두 그대로 클라이언트에 간다", func(t *testing.T) {
		resp := do(t, "GET", "/identity/cookie", "", "")
		env.kratos.take()
		if got := resp.header.Values("Set-Cookie"); resp.status != 200 || len(got) != 2 || got[0] != "a=1; Path=/; HttpOnly" || got[1] != "b=2; Path=/" {
			t.Fatalf("응답이 다름: %d %v", resp.status, resp.header)
		}
	})

	t.Run("Kratos의 303 응답은 따라가지 않고 Location과 함께 그대로 돌려준다", func(t *testing.T) {
		resp := do(t, "GET", "/identity/redirect", "", "")
		got := env.kratos.take()
		if resp.status != 303 || resp.header.Get("Location") != "https://app.example.com/login?flow=f1" || len(got) != 1 {
			t.Fatalf("응답 %d %v, Kratos가 받은 요청: %+v", resp.status, resp.header, got)
		}
	})
}
