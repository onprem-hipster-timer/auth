//go:build integration

package integration

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithPolicyRoutes(t *testing.T) {
	env := startPolicy(t)
	waitForHealth(t, 200, 30*time.Second)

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
		{"/x?next=/identity/y", false, "/x?next=/identity/y"},
		{"/.well-known/anything", false, "/.well-known/anything"},
		{"/health/ready/", false, "/health/ready/"},
		{"/alive", false, "/alive"},
		{"//", false, "//"},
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

	for _, path := range []string{"/health/ready", "/health/ready?x=1"} {
		t.Run(path+" GET은 Kratos와 Hydra에 경로 그대로 한 번씩 닿고 인가 서비스에는 닿지 않는다", func(t *testing.T) {
			doReady(t, path)
			atConsent, atHydra, atKratos := env.consent.take(), env.hydra.take(), env.kratos.take()
			require.Len(t, atKratos, 1, "Kratos가 받은 요청: %+v", atKratos)
			require.Equal(t, path, atKratos[0].uri)
			require.Len(t, atHydra, 1, "Hydra가 받은 요청: %+v", atHydra)
			require.Equal(t, path, atHydra[0].uri)
			require.Empty(t, atConsent, "인가 서비스가 받은 요청")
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
		name := map[bool]string{true: "인가 서비스에만", false: "Hydra에만"}[r.toConsent]
		t.Run(r.path+" GET은 "+name+" 경로 그대로 닿는다", func(t *testing.T) {
			do(t, "GET", r.path, "", "")
			atHydra, atConsent, atKratos := env.hydra.take(), env.consent.take(), env.kratos.take()
			reached, missed := atHydra, atConsent
			if r.toConsent {
				reached, missed = atConsent, atHydra
			}
			require.Len(t, reached, 1, "Hydra가 받은 요청: %+v, 인가 서비스가 받은 요청: %+v", atHydra, atConsent)
			require.Equal(t, strings.Replace(r.path, "/a/..", "", 1), reached[0].uri, "Hydra가 받은 요청: %+v, 인가 서비스가 받은 요청: %+v", atHydra, atConsent)
			require.Empty(t, missed, "Hydra가 받은 요청: %+v, 인가 서비스가 받은 요청: %+v", atHydra, atConsent)
			require.Empty(t, atKratos, "Kratos가 받은 요청")
		})
	}
}

func TestEnvoyWithPolicyRoot(t *testing.T) {
	env := startPolicy(t)

	for _, path := range []string{"/", "/?x=1"} {
		t.Run("GET "+path+" 요청은 Envoy가 404로 응답하고 policy 서비스를 호출하지 않으며 Kratos와 Hydra로 전달하지 않는다", func(t *testing.T) {
			before := env.processStreams.Load()
			resp := do(t, "GET", path, "", "")
			kratos, hydra := env.kratos.take(), env.hydra.take()
			require.Equal(t, 404, resp.status, "응답 %+v, Kratos가 받은 요청: %+v, Hydra가 받은 요청: %+v", resp, kratos, hydra)
			require.Equal(t, before, env.processStreams.Load(), "policy 서비스가 받은 스트림 수")
			require.Empty(t, kratos, "Kratos가 받은 요청")
			require.Empty(t, hydra, "Hydra가 받은 요청")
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
		{"GET", "/identity//admin/identities"},
		{"DELETE", "//identity/admin//identities/x"},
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
