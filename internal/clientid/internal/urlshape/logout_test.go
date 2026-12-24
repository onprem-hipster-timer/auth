package urlshape_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
)

func TestAllowsLogoutURI(t *testing.T) {
	for _, c := range []struct {
		name, redirectURI, uri string
		want                   bool
	}{
		{"호스트가 같고 경로와 쿼리가 다르면", "https://app.example.com/cb", "https://app.example.com/bye?a=b", true},
		{"호스트와 포트가 같으면", "https://app.example.com:8443/cb", "https://app.example.com:8443/bye", true},
		{"포트가 다르면", "https://app.example.com/cb", "https://app.example.com:8443/bye", false},
		{"하위 도메인이면", "https://app.example.com/cb", "https://a.app.example.com/bye", false},
		{"http 주소이면", "https://app.example.com/cb", "http://app.example.com/bye", false},
		{"둘 다 루프백 http 주소이면", "http://127.0.0.1/cb", "http://127.0.0.1/bye", false},
		{"프래그먼트가 있으면", "https://app.example.com/cb", "https://app.example.com/bye#a", false},
	} {
		t.Run("로그아웃 후 주소가 redirect URI와 "+c.name+" 받는지 확인한다", func(t *testing.T) {
			require.Equal(t, c.want, urlshape.AllowsLogoutURI(c.redirectURI, c.uri))
		})
	}
}
