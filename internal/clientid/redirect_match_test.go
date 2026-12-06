package clientid_test

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// redirectMatches는 문서에 적은 redirect URI 하나와, 인가 요청의 redirect_uri 중 받는 것과 받지 않는 것이다.
var redirectMatches = []struct {
	registered       string
	allowed, refused []string
}{
	{
		"http://127.0.0.1/callback",
		[]string{"http://127.0.0.1/callback", "http://127.0.0.1:1/callback", "http://127.0.0.1:8080/callback",
			"http://127.0.0.1:65535/callback"},
		[]string{"http://127.0.0.1:0/callback", "http://127.0.0.1:65536/callback", "http://127.0.0.1:080/callback",
			"http://127.0.0.1:/callback", "http://127.0.0.1:8080/callback/", "http://127.0.0.1:8080/Callback",
			"http://127.0.0.1:8080/%63allback", "http://127.0.0.1:8080/callback?a=1", "http://127.0.0.1:8080/callback?",
			"http://127.0.0.1:8080/callback#a", "http://127.0.0.1:8080/callback#", "http://localhost:8080/callback",
			"http://[::1]:8080/callback", "http://127.0.0.2:8080/callback", "http://127.000.000.001:8080/callback",
			"https://127.0.0.1:8080/callback", "HTTP://127.0.0.1:8080/callback", "http://user@127.0.0.1:8080/callback",
			"http://127.0.0.1:8080/callback/../callback", "http://127.0.0.1:8080", ""},
	},
	{
		"http://127.0.0.1:33418/",
		[]string{"http://127.0.0.1:33418/", "http://127.0.0.1/", "http://127.0.0.1:50000/"},
		[]string{"http://127.0.0.1:50000", "http://127.0.0.1:50000/callback", "http://127.0.0.1:50000//"},
	},
	{
		"http://[::1]:8080/callback",
		[]string{"http://[::1]/callback", "http://[::1]:9/callback"},
		[]string{"http://[0:0:0:0:0:0:0:1]:9/callback", "http://127.0.0.1:9/callback", "http://localhost:9/callback"},
	},
	{
		"http://localhost/callback",
		[]string{"http://localhost:54321/callback"},
		[]string{"http://LOCALHOST:54321/callback", "http://localhost.:54321/callback", "http://127.0.0.1:54321/callback"},
	},
	{
		appCallback,
		[]string{appCallback},
		[]string{appCallback + "/", "https://APP.example.com/callback", "https://app.example.com:443/callback",
			"https://app.example.com:8443/callback", "https://app.example.com/callback?", "https://app.example.com/callback#",
			"https://app.example.com/%63allback", "http://app.example.com/callback", "https://app.example.com/Callback"},
	},
	{
		"https://app.example.com/callback?app=1",
		[]string{"https://app.example.com/callback?app=1"},
		[]string{"https://app.example.com/callback", "https://app.example.com/callback?app=1&b=2",
			"https://app.example.com/callback?app=2"},
	},
	{
		"https://localhost/callback",
		[]string{"https://localhost/callback"},
		[]string{"https://localhost:8443/callback", "http://localhost/callback", "http://localhost:8443/callback"},
	},
}

func TestAllowsRedirectURI(t *testing.T) {
	for _, m := range redirectMatches {
		client := parsed(t, "redirect_uris", []string{m.registered})
		for _, requested := range m.allowed {
			t.Run(m.registered+"를 적은 문서에 "+requested+"로 인가를 요청하면 받는다", func(t *testing.T) {
				assert.True(t, client.AllowsRedirectURI(requested))
			})
		}
		for _, requested := range m.refused {
			t.Run(m.registered+"를 적은 문서에 "+strconv.Quote(requested)+"로 인가를 요청하면 받지 않는다", func(t *testing.T) {
				assert.False(t, client.AllowsRedirectURI(requested))
			})
		}
	}
}

func TestAllowsRedirectURIAmongMany(t *testing.T) {
	client := parsed(t, "redirect_uris", []string{appCallback, "http://localhost/a", "http://127.0.0.1/b"})
	t.Run("여러 redirect URI 중 뒤의 루프백 주소와 포트만 다른 주소는 받는다", func(t *testing.T) {
		assert.True(t, client.AllowsRedirectURI("http://127.0.0.1:8080/b"))
	})
	t.Run("한 루프백 주소의 호스트와 다른 루프백 주소의 경로를 섞은 주소는 받지 않는다", func(t *testing.T) {
		assert.False(t, client.AllowsRedirectURI("http://127.0.0.1:8080/a"))
	})
}

func TestAllowsRedirectURILength(t *testing.T) {
	client := parsed(t, "redirect_uris", []string{uriOfLength("http://127.0.0.1/", clientid.MaxRedirectURILength-5)})
	path := client.RedirectURIs[0].URI[len("http://127.0.0.1"):]
	t.Run("포트를 붙여 2048바이트가 된 루프백 주소는 받는다", func(t *testing.T) {
		assert.True(t, client.AllowsRedirectURI("http://127.0.0.1:8080"+path))
	})
	t.Run("포트를 붙여 2049바이트가 된 루프백 주소는 받지 않는다", func(t *testing.T) {
		assert.False(t, client.AllowsRedirectURI("http://127.0.0.1:10000"+path))
	})
}

func TestAllowsRedirectURIRealDocument(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("testdata", "claude-code.json"))
	require.NoError(t, err)
	client, err := clientid.Parse("https://claude.ai/oauth/claude-code-client-metadata", body)
	require.NoError(t, err)
	for _, requested := range []string{"http://localhost:54321/callback", "http://127.0.0.1:8080/callback"} {
		t.Run("claude-code.json 문서에 "+requested+"로 인가를 요청하면 받는다", func(t *testing.T) {
			assert.True(t, client.AllowsRedirectURI(requested))
		})
	}
	refused := []string{"http://localhost:54321/other", "http://[::1]:54321/callback", "https://localhost:54321/callback"}
	for _, requested := range refused {
		t.Run("claude-code.json 문서에 "+requested+"로 인가를 요청하면 받지 않는다", func(t *testing.T) {
			assert.False(t, client.AllowsRedirectURI(requested))
		})
	}
}
