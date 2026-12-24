package clientid_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePostLogoutRedirectURIs(t *testing.T) {
	const field = "post_logout_redirect_uris"
	redirects := []string{appCallback, "https://app.example.com:8443/callback", "http://localhost/callback"}
	for name, c := range map[string]struct{ declared, want []string }{
		"redirect URI와 호스트가 같은 https 주소는 쓴다": {[]string{"https://app.example.com/bye?from=auth"}, []string{"https://app.example.com/bye?from=auth"}},
		"redirect URI와 호스트, 포트가 같은 주소는 쓴다":   {[]string{"https://app.example.com:8443/bye"}, []string{"https://app.example.com:8443/bye"}},
		"겹치는 주소는 한 번만 쓴다":                    {[]string{"https://app.example.com/bye", "https://app.example.com/bye"}, []string{"https://app.example.com/bye"}},
		"호스트가 다른 주소는 버리고 나머지를 쓴다":            {[]string{"https://other.example.com/bye", "https://app.example.com/bye"}, []string{"https://app.example.com/bye"}},
		"포트가 다른 주소는 버린다":                     {[]string{"https://app.example.com:9443/bye"}, nil},
		"https가 아닌 주소와 루프백 주소는 버린다":          {[]string{"http://app.example.com/bye", "http://localhost/bye", "app://bye"}, nil},
		"프래그먼트나 사용자 정보가 있는 주소는 버린다":          {[]string{"https://app.example.com/bye#x", "https://user@app.example.com/bye"}, nil},
		"빈 목록이면 없다":                          {[]string{}, nil},
	} {
		t.Run("post_logout_redirect_uris에서 "+name, func(t *testing.T) {
			client, err := parse(t, map[string]any{"redirect_uris": redirects, field: c.declared})
			require.NoError(t, err)
			assert.Equal(t, c.want, client.PostLogoutRedirectURIs)
		})
	}
	for name, value := range map[string]any{"문자열": "https://app.example.com/bye", "문자열이 아닌 항목이 있는 배열": []any{1}} {
		t.Run("post_logout_redirect_uris가 "+name+"인 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{field: value})
			requireInvalid(t, err)
		})
	}
}
