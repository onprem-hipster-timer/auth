package tempclaudecoderedirect_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/tempclaudecoderedirect"
)

const (
	sentURI  = "http://localhost:49152/callback"
	hydraURI = "http://127.0.0.1:49152/callback"
)

// documented는 문서의 redirect URI다.
var documented = []string{"https://app.example.com/cb", "http://localhost/callback", "http://localhost:3118/fixed",
	"http://localhost/both", "http://localhost:3118/both", "http://localhost/", "http://localhost/a%2Fb", "http://127.0.0.1/ip", "http://[::1]/ip6"}

// authPath는 redirectURI로 보내는 인가 요청의 :path다. extra는 더할 쿼리 매개변수의 이름, 값 쌍이다.
func authPath(redirectURI string, extra ...string) string {
	q := url.Values{"client_id": {"https://app.example.com/c"}, "redirect_uri": {redirectURI}, "state": {"a b&c"}}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Add(extra[i], extra[i+1])
	}
	return "/oauth2/auth?" + q.Encode()
}

// queryOf는 :path의 쿼리 문자열이다.
func queryOf(t *testing.T, path string) url.Values {
	t.Helper()
	_, raw, _ := strings.Cut(path, "?")
	q, err := url.ParseQuery(raw)
	require.NoError(t, err)
	return q
}

func TestRegistered(t *testing.T) {
	for name, c := range map[string]struct{ uris, want []string }{
		"포트 없는 localhost 주소에는 127.0.0.1 표기를 더한다": {
			[]string{"http://localhost/cb", "https://app.example.com/cb"},
			[]string{"http://localhost/cb", "https://app.example.com/cb", "http://127.0.0.1/cb"}},
		"문서에 127.0.0.1 표기가 이미 있으면 더하지 않는다": {
			[]string{"http://localhost/callback", "http://127.0.0.1/callback"}, []string{"http://localhost/callback", "http://127.0.0.1/callback"}},
		"경로가 다른 127.0.0.1 주소만 있으면 더한다": {
			[]string{"http://127.0.0.1/a", "http://localhost/b"}, []string{"http://127.0.0.1/a", "http://localhost/b", "http://127.0.0.1/b"}},
		"포트를 적은 localhost 주소와 IP 주소, https 주소는 그대로 둔다": {
			[]string{"http://localhost:3118/cb", "http://[::1]/cb", "https://localhost/cb"},
			[]string{"http://localhost:3118/cb", "http://[::1]/cb", "https://localhost/cb"}},
	} {
		t.Run(name, func(t *testing.T) {
			before := strings.Join(c.uris, " ")
			assert.Equal(t, c.want, tempclaudecoderedirect.Registered(c.uris))
			assert.Equal(t, before, strings.Join(c.uris, " "), "받은 목록은 바꾸지 않는다")
		})
	}
}

func TestAuthorizeRewritten(t *testing.T) {
	for sent, want := range map[string]string{
		sentURI:                       hydraURI,
		"http://localhost:1/callback": "http://127.0.0.1:1/callback",
		"http://localhost:65535/both": "http://127.0.0.1:65535/both",
		"http://localhost:5000/":      "http://127.0.0.1:5000/",
		"http://localhost:5000/a%2Fb": "http://127.0.0.1:5000/a%2Fb",
	} {
		t.Run(sent+"는 127.0.0.1 표기로 바꾸고 인가 응답은 보낸 표기로 되돌린다", func(t *testing.T) {
			first, err := tempclaudecoderedirect.Authorize(authPath(sent, "scope", "openid"), documented)
			require.NoError(t, err)
			q := queryOf(t, first.Path)
			assert.True(t, strings.HasPrefix(first.Path, "/oauth2/auth?"))
			assert.Equal(t, url.Values{"client_id": {"https://app.example.com/c"}, "state": {"a b&c"}, "scope": {"openid"},
				"redirect_uri": {want}, tempclaudecoderedirect.HostParam: {"localhost"}}, q)
			assert.Equal(t, sent, tempclaudecoderedirect.ClientRedirectURI(q))
			assert.Equal(t, sent+"?error=x", first.Location(want+"?error=x"))

			again, err := tempclaudecoderedirect.Authorize(first.Path+"&consent_verifier=v", documented)
			require.NoError(t, err)
			assert.Empty(t, again.Path, "이미 바꾼 요청은 다시 바꾸지 않는다")
			assert.Equal(t, sent+"?code=c", again.Location(want+"?code=c"))
		})
	}
}

func TestAuthorizeUntouched(t *testing.T) {
	for name, sent := range map[string]string{
		"포트 없는 localhost 주소":                     "http://localhost/callback",
		"문서에 포트를 적은 localhost 주소":                "http://localhost:3118/fixed",
		"문서에 적은 포트와 다른 주소":                       "http://localhost:3119/fixed",
		"문서에 포트를 적은 주소와 적지 않은 주소가 모두 있을 때 적은 주소": "http://localhost:3118/both",
		"127.0.0.1 주소": "http://127.0.0.1:5000/ip",
		"[::1] 주소":     "http://[::1]:5000/ip6",
		"문서에 127.0.0.1로만 적은 경로": "http://localhost:5000/ip",
		"https 주소":               "https://app.example.com/cb",
		"https localhost 주소":     "https://localhost:5000/callback",
		"대문자가 섞인 호스트":            "http://Localhost:5000/callback",
		"대문자가 섞인 스킴":             "HTTP://localhost:5000/callback",
		"끝에 점이 있는 호스트":           "http://localhost.:5000/callback",
		"localhost로 시작하는 다른 호스트": "http://localhost.example.com:5000/callback",
		"포트 0":          "http://localhost:0/callback",
		"65536 포트":      "http://localhost:65536/callback",
		"0으로 시작하는 포트":   "http://localhost:05000/callback",
		"부호가 있는 포트":     "http://localhost:+5000/callback",
		"빈 포트":          "http://localhost:/callback",
		"수가 아닌 포트":      "http://localhost:5000a/callback",
		"사용자 정보가 있는 주소": "http://user@localhost:5000/callback",
		"포트 자리 뒤에 다른 호스트가 있는 주소": "http://localhost:5000@app.example.com/callback",
		"경로가 없는 주소":              "http://localhost:5000",
		"경로가 다른 주소":              "http://localhost:5000/other",
		"경로 끝에 /가 더 있는 주소":       "http://localhost:5000/callback/",
		"경로의 대소문자가 다른 주소":        "http://localhost:5000/Callback",
		"점 세그먼트가 있는 주소":          "http://localhost:5000/x/../callback",
		"쿼리가 있는 주소":              "http://localhost:5000/callback?x=1",
		"빈 쿼리가 있는 주소":            "http://localhost:5000/callback?",
		"프래그먼트가 있는 주소":           "http://localhost:5000/callback#x",
		"경로를 퍼센트 인코딩으로 적은 주소":    "http://localhost:5000/%63allback",
		"퍼센트 인코딩의 대소문자가 다른 주소":   "http://localhost:5000/a%2fb",
		"빈 주소": "",
	} {
		t.Run(name+"의 인가 요청과 토큰 요청은 바꾸지 않는다", func(t *testing.T) {
			a, err := tempclaudecoderedirect.Authorize(authPath(sent, "response_mode", "form_post"), documented)
			require.NoError(t, err)
			assert.Equal(t, tempclaudecoderedirect.Authorization{}, a)
			body := []byte(url.Values{"redirect_uri": {sent}}.Encode())
			assert.Equal(t, string(body), string(tempclaudecoderedirect.TokenBody(body, func() []string { return documented })))
		})
	}
}

func TestAuthorizeHostParam(t *testing.T) {
	for name, path := range map[string]string{
		"매개변수가 둘인":                    authPath(hydraURI, tempclaudecoderedirect.HostParam, "localhost", tempclaudecoderedirect.HostParam, "localhost"),
		"매개변수가 비어 있는":                 authPath(hydraURI, tempclaudecoderedirect.HostParam, ""),
		"매개변수가 [::1]인":                authPath(hydraURI, tempclaudecoderedirect.HostParam, "[::1]"),
		"매개변수가 다른 호스트인":               authPath(hydraURI, tempclaudecoderedirect.HostParam, "app.example.com"),
		"매개변수의 대소문자가 다른":              authPath(hydraURI, tempclaudecoderedirect.HostParam, "LOCALHOST"),
		"redirect_uri가 localhost 표기인": authPath(sentURI, tempclaudecoderedirect.HostParam, "localhost"),
		"redirect_uri가 https 주소인":     authPath("https://app.example.com/cb", tempclaudecoderedirect.HostParam, "localhost"),
		"redirect_uri에 포트가 없는":        authPath("http://127.0.0.1/callback", tempclaudecoderedirect.HostParam, "localhost"),
		"redirect_uri가 [::1] 표기인":     authPath("http://[::1]:49152/callback", tempclaudecoderedirect.HostParam, "localhost"),
		"되돌린 주소의 경로가 문서에 없는":          authPath("http://127.0.0.1:49152/ip", tempclaudecoderedirect.HostParam, "localhost"),
		"되돌린 주소가 문서에 포트까지 적혀 있는":      authPath("http://127.0.0.1:3118/both", tempclaudecoderedirect.HostParam, "localhost"),
		"redirect_uri가 없는":            "/oauth2/auth?" + tempclaudecoderedirect.HostParam + "=localhost",
	} {
		t.Run(name+" 요청은 받지 않는다", func(t *testing.T) {
			a, err := tempclaudecoderedirect.Authorize(path, documented)
			require.ErrorContains(t, err, tempclaudecoderedirect.HostParam)
			assert.Equal(t, tempclaudecoderedirect.Authorization{}, a)
		})
	}
}

func TestAuthorizeResponseMode(t *testing.T) {
	marked := authPath(hydraURI, tempclaudecoderedirect.HostParam, "localhost")
	for mode, accepted := range map[string]bool{"": true, "query": true, "fragment": true, "form_post": false, "FORM_POST": false, "jwt": false} {
		for _, path := range []string{authPath(sentURI), marked} {
			t.Run("response_mode "+mode+"인 "+path, func(t *testing.T) {
				_, err := tempclaudecoderedirect.Authorize(path+"&response_mode="+mode, documented)
				assert.Equal(t, accepted, err == nil, "오류 %v", err)
			})
		}
	}
}

func TestLocation(t *testing.T) {
	a, err := tempclaudecoderedirect.Authorize(authPath(sentURI), documented)
	require.NoError(t, err)
	for location, want := range map[string]string{
		hydraURI + "?code=c&state=s":                      sentURI + "?code=c&state=s",
		hydraURI + "#code=c":                              sentURI + "#code=c",
		hydraURI:                                          sentURI,
		hydraURI + "x?code=c":                             hydraURI + "x?code=c",
		hydraURI + "/?code=c":                             hydraURI + "/?code=c",
		"http://127.0.0.1:4915/callback?code=c":           "http://127.0.0.1:4915/callback?code=c",
		"https://auth.example.com/oauth2/fallbacks/error": "https://auth.example.com/oauth2/fallbacks/error",
		"https://app.example.com/?next=" + hydraURI:       "https://app.example.com/?next=" + hydraURI,
		"": "",
	} {
		t.Run("인가 응답 주소 "+location, func(t *testing.T) {
			assert.Equal(t, want, a.Location(location))
			assert.Equal(t, location, tempclaudecoderedirect.Authorization{}.Location(location), "바꾸지 않은 요청의 응답은 그대로다")
		})
	}
}

func TestClientRedirectURI(t *testing.T) {
	for name, c := range map[string]struct {
		query url.Values
		want  string
	}{
		"매개변수가 없으면 그대로":                   {url.Values{"redirect_uri": {hydraURI}}, hydraURI},
		"매개변수가 localhost이면 localhost 표기로": {url.Values{"redirect_uri": {hydraURI}, tempclaudecoderedirect.HostParam: {"localhost"}}, sentURI},
		"매개변수가 다른 값이면 그대로":                {url.Values{"redirect_uri": {hydraURI}, tempclaudecoderedirect.HostParam: {"x"}}, hydraURI},
		"redirect_uri가 없으면 빈 문자열로":        {url.Values{}, ""},
	} {
		t.Run(name+" 읽는다", func(t *testing.T) { assert.Equal(t, c.want, tempclaudecoderedirect.ClientRedirectURI(c.query)) })
	}
}
