package tempclaudecoderedirect_test

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/tempclaudecoderedirect"
)

func TestTokenBody(t *testing.T) {
	t.Run("포트를 적은 localhost redirect_uri는 인가 요청과 같은 표기로 바꾸고 나머지 값은 그대로 둔다", func(t *testing.T) {
		form := url.Values{"redirect_uri": {sentURI}, "code": {"a+b/c="}, "client_id": {"https://app.example.com/c"}, "x": {"1", "2"}}
		got, err := url.ParseQuery(string(tempclaudecoderedirect.TokenBody([]byte(form.Encode()), func() []string { return documented })))
		require.NoError(t, err)
		form.Set("redirect_uri", hydraURI)
		assert.Equal(t, form, got)
	})
	for name, body := range map[string]string{
		"redirect_uri가 없는": "grant_type=refresh_token", "redirect_uri가 둘인": "redirect_uri=" + sentURI + "&redirect_uri=" + sentURI,
		"읽을 수 없는": "redirect_uri=" + sentURI + "&%zz", "127.0.0.1 주소를 담은": "redirect_uri=" + hydraURI, "빈": "",
	} {
		t.Run(name+" 본문은 클라이언트의 redirect URI를 묻지 않고 그대로 둔다", func(t *testing.T) {
			got := tempclaudecoderedirect.TokenBody([]byte(body), func() []string {
				assert.Fail(t, "redirect URI를 물음")
				return documented
			})
			assert.Equal(t, body, string(got))
		})
	}
	t.Run("클라이언트의 redirect URI를 모르면 그대로 둔다", func(t *testing.T) {
		body := "redirect_uri=" + sentURI
		assert.Equal(t, body, string(tempclaudecoderedirect.TokenBody([]byte(body), func() []string { return nil })))
	})
}
