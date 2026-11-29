//go:build integration

package integration

import (
	"maps"
	"net/http"
	"slices"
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

func TestEnvoyWithPolicyHeaders(t *testing.T) {
	env := startPolicy(t)

	t.Run("Kratos로 가는 요청은 허용 목록의 헤더만 Kratos 주소의 Host로 닿는다", func(t *testing.T) {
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
			"X-Request-Id":          {"r1"},
			"X-Envoy-Original-Path": {"/x"},
			"User-Agent":            {"test"},
		}, "")
		got := env.kratos.take()
		t.Logf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		want := http.Header{
			"X-Session-Token":   {"ory_st_abc"},
			"Authorization":     {"Bearer ory_st_abc"},
			"Accept":            {"application/json"},
			"X-Forwarded-Host":  {"api.example.com"},
			"X-Forwarded-Proto": {"https"},
			"X-Client-Ip":       {"203.0.113.7"},
		}
		if resp.status != 200 || len(got) != 1 || got[0].host != "127.0.0.1:4433" || !maps.EqualFunc(got[0].header, want, slices.Equal) {
			t.Fatalf("Kratos가 받은 요청이 다름: %+v", got)
		}
	})

	t.Run("X-Forwarded-Proto 없이 보낸 요청은 Envoy가 붙인 X-Forwarded-Proto: http 하나만 지닌 채 Kratos에 닿는다", func(t *testing.T) {
		send(t, "GET", "/identity/sessions/whoami", http.Header{}, "")
		got := env.kratos.take()
		t.Logf("Kratos가 받은 요청: %+v", got)
		if len(got) != 1 || !maps.EqualFunc(got[0].header, http.Header{"X-Forwarded-Proto": {"http"}}, slices.Equal) {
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

func TestEnvoyWithPolicyResponses(t *testing.T) {
	env := startPolicy(t)

	t.Run("Kratos 응답의 Set-Cookie는 클라이언트에 가지 않는다", func(t *testing.T) {
		resp := do(t, "GET", "/identity/cookie", "", "")
		env.kratos.take()
		if resp.status != 200 || resp.header.Values("Set-Cookie") != nil {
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
