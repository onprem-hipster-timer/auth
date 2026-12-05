package oauthflow_test

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAuthorizeForm(t *testing.T) {
	e := newEnv(t, callback)
	const form = "application/x-www-form-urlencoded"
	urlClient := "client_id=" + url.QueryEscape(docURL)
	t.Run("client_id가 https 주소가 아닌 본문의 인가 요청은 받는다", func(t *testing.T) {
		require.NoError(t, e.service.AuthorizeForm("/oauth2/auth?state=s", form, []byte("client_id=c1&response_type=code")))
		require.NoError(t, e.service.AuthorizeForm("/oauth2/auth?client_id=c1", "", nil))
	})
	for name, tc := range map[string]struct{ path, contentType, body string }{
		"본문의 client_id가 https 주소인 요청": {"/oauth2/auth", form, urlClient},
		"쿼리의 client_id가 https 주소인 요청": {"/oauth2/auth?" + urlClient, form, "client_id=c1"},
		"멀티파트 본문의 client_id가 https 주소인 요청": {"/oauth2/auth", "multipart/form-data; boundary=b0",
			"--b0\r\nContent-Disposition: form-data; name=\"client_id\"\r\n\r\n" + docURL + "\r\n--b0--\r\n"},
		"읽을 수 없는 멀티파트 본문의 요청": {"/oauth2/auth", "multipart/form-data; boundary=b0", "--x"},
	} {
		t.Run(name+"은 받지 않는다", func(t *testing.T) {
			requireRefused(t, e.service.AuthorizeForm(tc.path, tc.contentType, []byte(tc.body)), false)
		})
	}
	require.Zero(t, e.doc.count())
}
