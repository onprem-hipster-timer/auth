package hydranames_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/ory/hydranames"
)

func TestStandardScopes(t *testing.T) {
	for name, c := range map[string]struct{ scopes, want []string }{
		"offline은 같은 자리에 offline_access로 적는다":                 {[]string{"openid", "offline", "mcp:read"}, []string{"openid", "offline_access", "mcp:read"}},
		"offline_access는 그대로 둔다":                              {[]string{"openid", "offline_access"}, []string{"openid", "offline_access"}},
		"offline 뒤에 offline_access가 있으면 offline 자리에 한 번만 적는다": {[]string{"offline", "openid", "offline_access"}, []string{"offline_access", "openid"}},
		"offline_access 뒤에 offline이 있으면 offline_access만 남긴다":  {[]string{"offline_access", "openid", "offline"}, []string{"offline_access", "openid"}},
		"다른 scope도 여러 번 있으면 처음 것만 남긴다":                        {[]string{"b", "a", "b"}, []string{"b", "a"}},
		"offline으로 시작하는 다른 이름과 대소문자가 다른 이름은 바꾸지 않는다":          {[]string{"offline:read", "Offline"}, []string{"offline:read", "Offline"}},
		"scope가 nil이면 빈 목록이다":                                 {nil, []string{}},
		"scope가 빈 목록이면 빈 목록이다":                                {[]string{}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, c.want, hydranames.StandardScopes(c.scopes))
		})
	}
	t.Run("받은 목록은 바꾸지 않는다", func(t *testing.T) {
		scopes := []string{"offline", "openid", "offline_access"}
		got := hydranames.StandardScopes(scopes)
		got[1] = "changed"
		require.Equal(t, []string{"offline", "openid", "offline_access"}, scopes)
	})
}
