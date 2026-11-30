//go:build integration

package integration

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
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

// do는 address(Envoy 주소로 시작)로 header를 붙여 요청한다. send와 같이 originHeader를 붙인다.
func (b *browser) do(t *testing.T, method, address string, header http.Header, body string) reply {
	t.Helper()
	require.True(t, strings.HasPrefix(address, envoyURL+"/"), "Envoy 주소가 아님: %s", address)
	req, err := http.NewRequestWithContext(t.Context(), method, address, strings.NewReader(body))
	require.NoError(t, err)
	if header != nil {
		req.Header = header.Clone()
	}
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

// pkce는 PKCE code_verifier와 그 S256 code_challenge다.
func pkce(t *testing.T) (verifier, challenge string) {
	t.Helper()
	buf := make([]byte, 32)
	_, err := rand.Read(buf)
	require.NoError(t, err)
	verifier = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

// newPublicClient는 Hydra 관리 API로 body에 token_endpoint_auth_method none을 더한 공개 클라이언트를 만들고 그 id를 반환한다.
func newPublicClient(t *testing.T, body map[string]any) string {
	t.Helper()
	body["token_endpoint_auth_method"] = "none"
	data, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), "POST", hydraClients, strings.NewReader(string(data)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var created struct {
		ID string `json:"client_id"`
	}
	require.Equal(t, 201, resp.StatusCode, "클라이언트 생성 응답")
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&created), "클라이언트 생성 응답")
	require.NotEmpty(t, created.ID, "클라이언트 생성 응답")
	return created.ID
}

// authorization은 공개 클라이언트의 인가 코드 + PKCE 요청 하나다.
type authorization struct {
	clientID, verifier, scope, audience string
}

// newAuthorization은 skipConsent인 공개 클라이언트(refresh_token 허용, scope openid offline_access, audience app-api)를 만들고
// 그 클라이언트의 인가 요청을 준비한다.
func newAuthorization(t *testing.T, skipConsent bool) authorization {
	t.Helper()
	id := newPublicClient(t, map[string]any{
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"},
		"redirect_uris": []string{hydraCallback}, "scope": "openid offline_access", "audience": []string{"app-api"},
		"skip_consent": skipConsent,
	})
	verifier, _ := pkce(t)
	return authorization{clientID: id, verifier: verifier, scope: "openid offline_access", audience: "app-api"}
}

// url은 a의 /oauth2/auth 주소다.
func (a authorization) url() string {
	sum := sha256.Sum256([]byte(a.verifier))
	return envoyURL + "/oauth2/auth?" + url.Values{
		"client_id": {a.clientID}, "response_type": {"code"}, "redirect_uri": {hydraCallback}, "state": {"state-12345678"},
		"scope": {a.scope}, "audience": {a.audience}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}.Encode()
}

// loginChallenge는 b로 a의 인가 요청을 보내 Hydra가 이동시키는 로그인 화면 주소와 그 login_challenge를 반환한다.
func (a authorization) loginChallenge(t *testing.T, b *browser) (location, challenge string) {
	t.Helper()
	resp := b.do(t, "GET", a.url(), nil, "")
	u, err := url.Parse(resp.header.Get("Location"))
	require.Equal(t, 302, resp.status, "인가 요청 응답, Location %q", resp.header.Get("Location"))
	require.NoError(t, err, "인가 요청 응답의 Location %q", resp.header.Get("Location"))
	require.NotEmpty(t, u.Query().Get("login_challenge"), "인가 요청 응답의 Location %q", resp.header.Get("Location"))
	return resp.header.Get("Location"), u.Query().Get("login_challenge")
}

// browserLogin은 b로 login_challenge가 challenge인 Kratos 브라우저 로그인 플로우를 만들고 identifier와 password를 header와 함께
// 제출한 응답을 반환한다. challenge가 비면 login_challenge 없이 만든다.
func browserLogin(t *testing.T, b *browser, challenge, identifier string, header http.Header) reply {
	t.Helper()
	query := ""
	if challenge != "" {
		query = url.Values{"login_challenge": {challenge}}.Encode()
	}
	flow := newBrowserFlow(t, b, "login", query)
	return flow.submitJSON(t, b, header, map[string]any{"method": "password", "identifier": identifier, "password": password})
}

// hydraRequest는 Hydra 관리 API의 로그인·승인 요청(kind는 login 또는 consent)을 읽는다.
func hydraRequest(t *testing.T, kind, challenge string) map[string]any {
	t.Helper()
	var request map[string]any
	getJSON(t, "http://127.0.0.1:"+strconv.Itoa(layout.HydraAdminPort)+"/admin/oauth2/auth/requests/"+kind+"?"+url.Values{kind + "_challenge": {challenge}}.Encode(), &request)
	return request
}
