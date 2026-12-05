//go:build integration

package integration

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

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

// authorization은 공개 클라이언트의 인가 코드 + PKCE 요청 하나다. prompt, responseMode가 비어 있지 않으면 인가 요청에 prompt,
// response_mode로 붙이고, audience가 비어 있으면 audience를 보내지 않으며, resource의 값마다 resource로 붙인다.
type authorization struct {
	clientID, verifier, scope, audience, prompt, responseMode string
	resource                                                  []string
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
	query := url.Values{
		"client_id": {a.clientID}, "response_type": {"code"}, "redirect_uri": {hydraCallback}, "state": {"state-12345678"},
		"scope": {a.scope}, "audience": {a.audience}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	if a.prompt != "" {
		query.Set("prompt", a.prompt)
	}
	if a.responseMode != "" {
		query.Set("response_mode", a.responseMode)
	}
	if a.audience == "" {
		query.Del("audience")
	}
	if len(a.resource) > 0 {
		query["resource"] = a.resource
	}
	return envoyURL + "/oauth2/auth?" + query.Encode()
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

// hydraRequest는 Hydra 관리 API의 로그인·인가 요청(kind는 login 또는 consent)을 읽는다.
func hydraRequest(t *testing.T, kind, challenge string) map[string]any {
	t.Helper()
	var request map[string]any
	getJSON(t, "http://127.0.0.1:"+strconv.Itoa(layout.HydraAdminPort)+"/admin/oauth2/auth/requests/"+kind+"?"+url.Values{kind + "_challenge": {challenge}}.Encode(), &request)
	return request
}
