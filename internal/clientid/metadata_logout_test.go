package clientid_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePostLogoutRedirectURIs(t *testing.T) {
	const field = "post_logout_redirect_uris"
	for name, declared := range map[string][]string{
		"redirect URI와 호스트가 같은 https 주소": {"https://app.example.com/bye?from=auth"},
		"redirect URI와 호스트나 포트가 다른 주소":   {"https://other.example.com/bye", "https://app.example.com:9443/bye"},
		"겹치는 주소": {"https://app.example.com/bye", "https://app.example.com/bye"},
	} {
		t.Run("post_logout_redirect_uris의 "+name+"는 문서에 적은 그대로 읽는다", func(t *testing.T) {
			assert.Equal(t, declared, parsed(t, field, declared).PostLogoutRedirectURIs)
		})
	}
	t.Run("post_logout_redirect_uris가 없거나 빈 목록이면 로그아웃 후 주소가 없다", func(t *testing.T) {
		assert.Empty(t, parsed(t, field, []string{}).PostLogoutRedirectURIs)
		client, err := parse(t, nil)
		require.NoError(t, err)
		assert.Empty(t, client.PostLogoutRedirectURIs)
	})
	for name, value := range map[string]any{
		"문자열": "https://app.example.com/bye",
		"문자열이 아닌 항목이 있는 배열": []any{1},
		"http 주소를 담은 배열":    []string{"http://app.example.com/bye"},
		"루프백 주소를 담은 배열":     []string{"https://app.example.com/bye", "http://127.0.0.1/bye"},
		"앱 스킴 주소를 담은 배열":    []string{"app://bye"},
		"프래그먼트가 있는 주소의 배열":  []string{"https://app.example.com/bye#x"},
		"사용자 정보가 있는 주소의 배열": []string{"https://user@app.example.com/bye"},
		"빈 문자열을 담은 배열":      []string{""},
	} {
		t.Run("post_logout_redirect_uris가 "+name+"인 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{field: value})
			requireInvalid(t, err)
		})
	}
}
