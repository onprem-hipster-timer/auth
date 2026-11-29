package layout

import "testing"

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
			got, ok := KratosPath(c.path)
			if ok != c.toKratos || got != c.kratos {
				t.Fatalf("KratosPath(%q) = %q, %v", c.path, got, ok)
			}
		})
	}
}
