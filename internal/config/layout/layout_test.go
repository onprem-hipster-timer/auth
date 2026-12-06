package layout_test

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestKratosPath(t *testing.T) {
	cases := []struct {
		path, kratos string
		toKratos     bool
	}{
		{"/identity/self-service/login?flow=a", "/self-service/login?flow=a", true},
		{"/identity/", "/", true},
		{"/identity/identity/x", "/identity/x", true},
		{"/identity//self-service/login", "//self-service/login", true},
		{"/identity", "", false},
		{"/identity?x=/identity/", "", false},
		{"/Identity/x", "", false},
		{"/IDENTITY/x", "", false},
		{"/identity%2Fx", "", false},
		{"//identity/x", "", false},
		{"/identityx/y", "", false},
		{"/oauth2/token?next=/identity/x", "", false},
		{"/.well-known/openid-configuration", "", false},
	}
	for _, c := range cases {
		name := map[bool]string{true: " 경로는 접두사를 떼고 Kratos로 간다", false: " 경로는 Hydra로 간다"}[c.toKratos]
		t.Run(c.path+name, func(t *testing.T) {
			got, ok := layout.KratosPath(c.path)
			require.Equal(t, c.toKratos, ok, "KratosPath(%q)", c.path)
			require.Equal(t, c.kratos, got, "KratosPath(%q)", c.path)
		})
	}
}

func TestAdminPathRegex(t *testing.T) {
	byPath := map[string]layout.AdminOperation{}
	for _, op := range layout.AdminOperations {
		byPath[op.Method+" "+op.Path] = op
	}
	cases := []struct {
		op, path string
		match    bool
	}{
		{"GET /admin/identities", "/identity/admin/identities", true},
		{"GET /admin/identities", "/identity/admin/identities?page_size=2&page_token=x", true},
		{"GET /admin/identities", "/identity/admin/identities/", false},
		{"GET /admin/identities", "/identity/admin/Identities", false},
		{"POST /admin/identities", "/identity/admin/identities", true},
		{"POST /admin/identities", "/identity/admin/identities?x=1", false},
		{"DELETE /admin/identities/{id}", "/identity/admin/identities/7f1c", true},
		{"DELETE /admin/identities/{id}", "/identity/admin/identities/", false},
		{"DELETE /admin/identities/{id}", "/identity/admin/identities/a/b", false},
		{"DELETE /admin/identities/{id}", "/identity/admin/identities/a%2Fb", false},
		{"DELETE /admin/identities/{id}", "/identity/admin/identities/a?x=1", false},
		{"DELETE /admin/identities/{id}", "/identity/admin/identities//a", false},
		{"DELETE /admin/identities/{id}/sessions", "/identity/admin/identities/7f1c/sessions", true},
		{"DELETE /admin/identities/{id}/sessions", "/identity/admin/identities/7f1c/sessions/", false},
		{"DELETE /admin/identities/{id}/credentials/totp", "/identity/admin/identities/7f1c/credentials/totp", true},
		{"DELETE /admin/identities/{id}/credentials/totp", "/identity/admin/identities/7f1c/credentials/TOTP", false},
		{"DELETE /admin/identities/{id}/credentials/totp", "/identity/admin/identities/7f1c/credentials/totp/", false},
		{"DELETE /admin/identities/{id}/credentials/totp", "/identity/admin/identities/7f1c/credentials/totp?x=1", false},
		{"DELETE /admin/identities/{id}/credentials/totp", "/identity/admin/identities/7f1c/credentials/password", false},
		{"DELETE /admin/identities/{id}/credentials/lookup_secret", "/identity/admin/identities/7f1c/credentials/lookup_secret", true},
		{"DELETE /admin/identities/{id}/credentials/lookup_secret", "/identity/admin/identities/7f1c/credentials/oidc", false},
		{"DELETE /admin/identities/{id}/credentials/lookup_secret", "/identity/admin/identities/7f1c/credentials/lookup_secret?identifier=x", false},
		{"DELETE /admin/oauth2/auth/sessions/consent", "/identity/admin/oauth2/auth/sessions/consent?subject=7f1c&all=true", true},
		{"DELETE /admin/oauth2/auth/sessions/consent", "/identity/admin/oauth2/auth/sessions/consent?subject=7f1c&client=c", true},
		{"DELETE /admin/oauth2/auth/sessions/consent", "/identity/admin/oauth2/auth/sessions/consent", true},
		{"DELETE /admin/oauth2/auth/sessions/consent", "/admin/oauth2/auth/sessions/consent?subject=7f1c", false},
		{"DELETE /admin/oauth2/auth/sessions/consent", "/identity/admin/oauth2/auth/sessions/consent/?subject=7f1c", false},
		{"DELETE /admin/oauth2/auth/sessions/consent", "/identity/admin/oauth2/auth/sessions/Consent?subject=7f1c", false},
		{"DELETE /admin/oauth2/auth/sessions/consent", "/identity/admin/oauth2/auth/sessions/consent/x", false},
		{"DELETE /admin/oauth2/auth/sessions/login", "/identity/admin/oauth2/auth/sessions/login?subject=7f1c", true},
		{"DELETE /admin/oauth2/auth/sessions/login", "/identity/admin/oauth2/auth/sessions/login/?subject=7f1c", false},
		{"DELETE /admin/oauth2/auth/sessions/login", "/identity/admin/oauth2/auth/sessions/logins?subject=7f1c", false},
	}
	for _, c := range cases {
		name := map[bool]string{true: "에 맞는다", false: "에 맞지 않는다"}[c.match]
		t.Run(c.path+"는 "+c.op+name, func(t *testing.T) {
			op, ok := byPath[c.op]
			require.True(t, ok, "AdminOperations에 %s가 없음", c.op)
			require.Equal(t, c.match, regexp.MustCompile(layout.AdminPathRegex(op)).MatchString(c.path), layout.AdminPathRegex(op))
		})
	}
}

func TestAdminOperationsHydra(t *testing.T) {
	t.Run("Hydra 관리 API로 전달하는 요청은 인가 세션과 로그인 세션의 철회 둘뿐이다", func(t *testing.T) {
		var got []string
		for _, op := range layout.AdminOperations {
			if op.Hydra {
				got = append(got, op.Method+" "+op.Path)
			}
		}
		require.Equal(t, []string{"DELETE /admin/oauth2/auth/sessions/consent", "DELETE /admin/oauth2/auth/sessions/login"}, got)
	})
}

func TestToConsent(t *testing.T) {
	for path, want := range map[string]bool{
		"/consent": true, "/consent?consent_challenge=c": true, "/consent/request?consent_challenge=c": true, "/consent/": true,
		layout.LogoutPath + "?logout_challenge=c": true,
		"/consents": false, "/Consent": false, "/x?next=/consent": false, "/identity/consent": false, "/oauth2/consent": false,
	} {
		name := map[bool]string{true: " 경로는 인가 서비스로 간다", false: " 경로는 인가 서비스로 가지 않는다"}[want]
		t.Run(path+name, func(t *testing.T) {
			require.Equal(t, want, layout.ToConsent(path), "ToConsent(%q)", path)
		})
	}
}

func TestRefreshHookPath(t *testing.T) {
	t.Run("RefreshHookPath는 Envoy가 인가 서비스나 Kratos로 전달하는 경로가 아니다", func(t *testing.T) {
		_, toKratos := layout.KratosPath(layout.RefreshHookPath)
		require.False(t, layout.ToConsent(layout.RefreshHookPath), "%s가 인가 서비스로 감", layout.RefreshHookPath)
		require.False(t, toKratos, "%s가 Kratos로 감", layout.RefreshHookPath)
	})
}
