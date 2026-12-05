package clientid_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// acceptedRedirects는 받는 redirect URI와 그 주소가 루프백 http 주소인지다.
var acceptedRedirects = []struct {
	uri      string
	loopback bool
}{
	{appCallback, false},
	{"https://app.example.com:8443/callback", false},
	{"https://app.example.com:65535/callback", false},
	{"https://xn--9n2bp8q.example.com/callback", false},
	{"https://app.example.com/callback?app=1", false},
	{"https://app.example.com", false},
	{"https://127.0.0.1/callback", false},
	{"https://localhost/callback", false},
	{"http://127.0.0.1/", true},
	{"http://127.0.0.1/callback", true},
	{"http://127.0.0.1:1/callback", true},
	{"http://127.0.0.1:65535/callback", true},
	{"http://[::1]/callback", true},
	{"http://[::1]:8080/callback", true},
	{"http://localhost/callback", true},
	{"http://localhost:54321/callback/", true},
}

// refusedRedirects는 받지 않는 redirect URI다.
var refusedRedirects = []string{
	"", "callback", "/callback", "com.example.app:/callback", "myapp://callback", "javascript:alert(1)",
	"ftp://app.example.com/callback", "HTTPS://app.example.com/callback", "Https://app.example.com/callback",
	"https:///callback", "https:app.example.com/callback", "https://user@app.example.com/callback",
	"https://app.example.com/callback#a", "https://app.example.com/callback#", "https://app.example.com/a b",
	"https://app.example.com/a\tb", "https://app.example.com/a\\b", "https://app.example.com/a\x7fb",
	"https://app.example.com/%zz", "https://app.example.com/앱", "https://*.example.com/callback",
	"https://app.example.com/callback/*", "https://app.example.com:*/callback", "https://APP.example.com/callback",
	"https://app.example.com./callback", "https://app_1.example.com/callback", "https://[2001:db8::1]/callback",
	"https://app.example.com:/callback", "https://app.example.com:0/callback", "https://app.example.com:65536/callback",
	"https://app.example.com:0443/callback",
	"http://app.example.com/callback", "http://127.0.0.2/callback", "http://127.1/callback",
	"http://0.0.0.0/callback", "http://LOCALHOST/callback", "http://Localhost/callback", "http://localhost./callback",
	"http://app.localhost/callback", "http://[::ffff:127.0.0.1]/callback", "http://[0:0:0:0:0:0:0:1]/callback",
	"http://[::1%25lo]/callback", "http://127.0.0.1:0/callback", "http://127.0.0.1:65536/callback",
	"http://127.0.0.1:080/callback", "http://127.0.0.1:/callback", "http://127.0.0.1:*/callback",
	"http://127.0.0.1", "http://[::1]", "http://localhost:8080", "http://127.0.0.1?a=1",
	"http://127.0.0.1/callback?a=1", "http://127.0.0.1/callback?", "http://127.0.0.1/callback#a",
	"http://127.0.0.1/callback#", "http://user@127.0.0.1/callback", "http://user:pass@localhost/callback",
	"http://127.0.0.1/a b", "http://localhost/a\\b",
}

func TestParseRedirectURI(t *testing.T) {
	for _, a := range acceptedRedirects {
		t.Run("redirect_uris가 "+a.uri+" 하나이면 받고 루프백인지 함께 알려 준다", func(t *testing.T) {
			client, err := parse(t, map[string]any{"redirect_uris": []string{a.uri}})
			require.NoError(t, err)
			assert.Equal(t, []clientid.RedirectURI{{URI: a.uri, Loopback: a.loopback}}, client.RedirectURIs)
			assert.Equal(t, a.loopback, client.LoopbackOnly())
		})
	}
	for _, uri := range refusedRedirects {
		t.Run("redirect_uris에 "+strconv.Quote(uri)+"가 있으면 받는 주소와 함께 있어도 문서를 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{"redirect_uris": []string{appCallback, uri}})
			requireInvalid(t, err)
		})
	}
}

// uriOfLength는 prefix 뒤에 경로를 붙여 길이가 n바이트인 주소다.
func uriOfLength(prefix string, n int) string {
	return prefix + strings.Repeat("a", n-len(prefix))
}

func TestParseRedirectURILength(t *testing.T) {
	for _, prefix := range []string{"https://app.example.com/", "http://127.0.0.1:8080/"} {
		t.Run(prefix+"로 시작하는 2048바이트 redirect URI는 받는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{"redirect_uris": []string{uriOfLength(prefix, clientid.MaxRedirectURILength)}})
			assert.NoError(t, err)
		})
		t.Run(prefix+"로 시작하는 2049바이트 redirect URI가 있는 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{"redirect_uris": []string{uriOfLength(prefix, clientid.MaxRedirectURILength+1)}})
			requireInvalid(t, err)
		})
	}
}

// callbacks는 서로 다른 https redirect URI n개다.
func callbacks(n int) []string {
	uris := make([]string, n)
	for i := range uris {
		uris[i] = appCallback + strconv.Itoa(i)
	}
	return uris
}

func TestParseRedirectURIList(t *testing.T) {
	t.Run("redirect URI가 20개이면 모두 받는다", func(t *testing.T) {
		client, err := parse(t, map[string]any{"redirect_uris": callbacks(clientid.MaxRedirectURIs)})
		require.NoError(t, err)
		assert.Len(t, client.RedirectURIs, clientid.MaxRedirectURIs)
	})
	refused := map[string]any{
		"21개":            callbacks(clientid.MaxRedirectURIs + 1),
		"0개":             []string{},
		"없음":             nil,
		"같은 주소가 두 번":     []string{appCallback, "http://127.0.0.1/callback", appCallback},
		"같은 루프백 주소가 두 번": []string{"http://localhost/callback", "http://localhost/callback"},
	}
	for name, v := range refused {
		t.Run("redirect_uris가 "+name+"인 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{"redirect_uris": v})
			requireInvalid(t, err)
		})
	}
	t.Run("끝의 /만 다른 주소는 겹치지 않고 문서의 순서대로 받는다", func(t *testing.T) {
		uris := []string{appCallback + "/", "http://127.0.0.1/callback", appCallback}
		client, err := parse(t, map[string]any{"redirect_uris": uris})
		require.NoError(t, err)
		assert.Equal(t, []clientid.RedirectURI{{uris[0], false}, {uris[1], true}, {uris[2], false}}, client.RedirectURIs)
		assert.False(t, client.LoopbackOnly())
	})
}

func TestLoopbackParts(t *testing.T) {
	for uri, want := range map[string][2]string{
		"http://localhost:5555/callback": {"localhost", "/callback"},
		"http://[::1]/cb/x":              {"[::1]", "/cb/x"},
		"http://127.0.0.1:1/":            {"127.0.0.1", "/"},
	} {
		t.Run(uri+"는 루프백 http 주소로 호스트와 경로를 나눈다", func(t *testing.T) {
			host, path, ok := clientid.LoopbackParts(uri)
			require.True(t, ok)
			assert.Equal(t, want, [2]string{host, path})
		})
	}
	for _, uri := range []string{"https://localhost/cb", "http://127.0.0.2/cb", "http://localhost:0/cb", "http://localhost"} {
		t.Run(uri+"는 루프백 http 주소가 아니다", func(t *testing.T) {
			_, _, ok := clientid.LoopbackParts(uri)
			assert.False(t, ok)
		})
	}
}
