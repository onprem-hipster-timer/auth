package layout

import "testing"

func TestToHydra(t *testing.T) {
	cases := []struct {
		path    string
		toHydra bool
	}{
		{"/oauth2/token", true},
		{"/oauth2/auth?client_id=a", true},
		{"/.well-known/jwks.json", true},
		{"/userinfo", true},
		{"/userinfo?schema=openid", true},
		{"/oauth2", false},
		{"/OAuth2/token", false},
		{"/userinfox", false},
		{"/userinfo/", false},
		{"/self-service/login?next=/oauth2/", false},
	}
	for _, c := range cases {
		name := map[bool]string{true: " 경로는 Hydra로 간다", false: " 경로는 Kratos로 간다"}[c.toHydra]
		t.Run(c.path+name, func(t *testing.T) {
			if got := ToHydra(c.path); got != c.toHydra {
				t.Fatalf("ToHydra(%q) = %v", c.path, got)
			}
		})
	}
}
