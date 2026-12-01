//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// secureJar는 http 주소에도 Secure 쿠키를 저장하고 보내는 쿠키 저장소다. Kratos는 Secure 쿠키를 설정하고, 테스트의 Envoy
// 주소는 http다.
type secureJar struct{ jar *cookiejar.Jar }

func (j secureJar) https(u *url.URL) *url.URL {
	c := *u
	c.Scheme = "https"
	return &c
}

func (j secureJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.jar.SetCookies(j.https(u), cookies)
}
func (j secureJar) Cookies(u *url.URL) []*http.Cookie { return j.jar.Cookies(j.https(u)) }

// browser는 쿠키를 유지하고 리다이렉트를 따라가지 않는 브라우저 자리의 클라이언트다.
type browser struct{ client *http.Client }

func newBrowser(t *testing.T) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &browser{client: &http.Client{Jar: secureJar{jar}, CheckRedirect: client.CheckRedirect}}
}

// do는 address(Envoy 주소로 시작)로 header를 붙여 요청한다. send와 같이 originHeader와 X-Forwarded-For를 붙인다.
func (b *browser) do(t *testing.T, method, address string, header http.Header, body string) reply {
	t.Helper()
	require.True(t, strings.HasPrefix(address, envoyURL+"/"), "Envoy 주소가 아님: %s", address)
	req, err := http.NewRequestWithContext(t.Context(), method, address, strings.NewReader(body))
	require.NoError(t, err)
	req.Header = withTestAddress(t, header)
	if originHeader != "" {
		req.Header.Set(originHeader, envvar.OriginHeaderValue.Value())
	}
	resp, err := b.client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	return reply{resp.StatusCode, resp.Header.Get("Content-Type"), string(data), resp.Header, err}
}

// cookie는 b가 Envoy 주소로 보낼 쿠키 중 이름이 name인 쿠키의 값이다.
func (b *browser) cookie(name string) string {
	u, _ := url.Parse(envoyURL + "/")
	for _, c := range b.client.Jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

// browserFlow는 브라우저 플로우를 만든 응답에서 읽은 값이다.
type browserFlow struct {
	ID, Action, CSRF string
	raw              reply
}

// newBrowserFlow는 b로 GET /identity/self-service/<kind>/browser?<query>를 JSON으로 요청해 브라우저 플로우를 만든다.
func newBrowserFlow(t *testing.T, b *browser, kind, query string) browserFlow {
	t.Helper()
	address := envoyURL + "/identity/self-service/" + kind + "/browser"
	if query != "" {
		address += "?" + query
	}
	resp := b.do(t, "GET", address, http.Header{"Accept": {"application/json"}}, "")
	var flow struct {
		ID string `json:"id"`
		UI struct {
			Action string `json:"action"`
			Nodes  []struct {
				Attributes struct {
					Name  string `json:"name"`
					Value any    `json:"value"`
				} `json:"attributes"`
			} `json:"nodes"`
		} `json:"ui"`
	}
	require.Equal(t, 200, resp.status, "%s 브라우저 플로우를 만들지 못함: %s", kind, resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &flow), "%s 브라우저 플로우를 만들지 못함: %s", kind, resp.body)
	require.NotEmpty(t, flow.ID, "%s 브라우저 플로우를 만들지 못함: %s", kind, resp.body)
	f := browserFlow{ID: flow.ID, Action: flow.UI.Action, raw: resp}
	for _, n := range flow.UI.Nodes {
		if n.Attributes.Name == "csrf_token" {
			f.CSRF, _ = n.Attributes.Value.(string)
		}
	}
	require.NotEmpty(t, f.CSRF, "csrf_token이 없음: %s", resp.body)
	return f
}

// submitJSON은 b로 플로우의 ui.action에 fields와 csrf_token을 담은 JSON 본문을 header와 함께 POST한다.
func (f browserFlow) submitJSON(t *testing.T, b *browser, header http.Header, fields map[string]any) reply {
	t.Helper()
	body := map[string]any{"csrf_token": f.CSRF}
	for k, v := range fields {
		body[k] = v
	}
	data, err := json.Marshal(body)
	require.NoError(t, err)
	h := http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json"}}
	for k, v := range header {
		h[k] = v
	}
	return b.do(t, "POST", f.Action, h, string(data))
}

// submitForm은 b로 플로우의 ui.action에 values와 csrf_token을 담은 폼 본문을 header와 함께 POST한다.
func (f browserFlow) submitForm(t *testing.T, b *browser, header http.Header, values url.Values) reply {
	t.Helper()
	body := url.Values{"csrf_token": {f.CSRF}}
	for k, v := range values {
		body[k] = v
	}
	h := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}, "Accept": {"application/json"}}
	for k, v := range header {
		h[k] = v
	}
	return b.do(t, "POST", f.Action, h, body.Encode())
}

// locationChange는 resp가 422 browser_location_change_required 응답이면 그 redirect_browser_to다.
func locationChange(t *testing.T, resp reply) string {
	t.Helper()
	var body struct {
		Error struct {
			ID string `json:"id"`
		} `json:"error"`
		RedirectBrowserTo string `json:"redirect_browser_to"`
	}
	require.Equal(t, 422, resp.status, "응답: %s", resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &body), "응답: %s", resp.body)
	require.Equal(t, "browser_location_change_required", body.Error.ID, "응답: %s", resp.body)
	require.NotEmpty(t, body.RedirectBrowserTo, "응답: %s", resp.body)
	return body.RedirectBrowserTo
}

// assertCookie는 resp의 Set-Cookie 중 이름이 prefix로 시작하는 쿠키가 Path=/, HttpOnly, Secure, SameSite=Lax인지 검사한다.
func assertCookie(t *testing.T, resp reply, prefix string) {
	t.Helper()
	for _, c := range resp.header.Values("Set-Cookie") {
		if !strings.HasPrefix(c, prefix) {
			continue
		}
		for _, attr := range []string{"; Path=/;", "; HttpOnly", "; Secure", "; SameSite=Lax"} {
			require.Contains(t, c, attr, "%s 쿠키", prefix)
		}
		return
	}
	require.Failf(t, "쿠키가 없음", "%s 쿠키, Set-Cookie %q", prefix, resp.header.Values("Set-Cookie"))
}
