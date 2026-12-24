//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/mailhook"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

// keysPath는 metadataClient가 키 집합을 게시하는 경로다.
const keysPath = "/oauth/jwks.json"

// metadataClient는 테스트 안의 TLS 서버가 client_id 주소의 문서로 답하는 클라이언트다. 문서 서버는 이름 풀이가 host를
// 127.0.0.1로 푸는 루프백 주소에서 받는다.
type metadataClient struct {
	id string
	// extra는 문서에 더하는 JSON 필드다. 앞에 쉼표가 있다
	extra string
	// keys가 있으면 keysPath에서 답하는 키 집합이다
	keys                   atomic.Pointer[[]byte]
	server                 *httptest.Server
	host                   string
	requests, keysRequests atomic.Int64
}

// newMetadataClient는 host의 /oauth/client.json을 client_id로 하고 redirectURIs를 담은 문서(max-age 300)로 답하는 문서 서버를
// 띄운다. 테스트가 끝나면 닫는다.
func newMetadataClient(t *testing.T, host string, redirectURIs ...string) *metadataClient {
	t.Helper()
	c := &metadataClient{id: "https://" + host + "/oauth/client.json", host: host}
	uris, err := json.Marshal(redirectURIs)
	require.NoError(t, err)
	doc := `{"client_id":"` + c.id + `","client_name":"통합 테스트 앱","grant_types":["authorization_code","refresh_token"],` +
		`"redirect_uris":` + string(uris)
	c.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if keys := c.keys.Load(); keys != nil && r.URL.Path == keysPath {
			c.keysRequests.Add(1)
			w.Header().Set("Content-Type", "application/jwk-set+json")
			_, _ = w.Write(*keys)
			return
		}
		c.requests.Add(1)
		if r.URL.Path != "/oauth/client.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "max-age=300")
		_, _ = io.WriteString(w, doc+c.extra+"}")
	}))
	t.Cleanup(c.server.Close)
	return c
}

// startClientIDPolicy는 문서를 c의 서버에서 가져오는 ClientIDs를 둔 policy 서비스(규칙은 policyRules)와 인가 서비스(startConsent)를
// 띄우고 Envoy가 policy 서비스를 거쳐 답할 때까지 기다린다. KRATOS_HOOK_URL이 있으면 hook-client(startHookClient),
// CLIENT_ID_METADATA_ENABLED이면 Smokescreen 자리(startSmokescreen)도 띄운다.
// 기록용 siteverify를 돌려준다. 테스트가 끝나면 멈춘다.
func startClientIDPolicy(t *testing.T, c *metadataClient) *siteverify {
	t.Helper()
	startConsent(t)
	turnstile, verifyURL := newSiteverify(t)
	hydraAdmin := "http://127.0.0.1:" + strconv.Itoa(layout.HydraAdminPort)
	settings, err := clientconfig.FromEnv()
	require.NoError(t, err)
	settings.Resources = []string{mcpResource}
	settings.Issuer = testIssuer
	server := extproc.NewGRPCServer(&extproc.Server{
		Courier: &mailhook.Hook{}, Rules: policyRules(verifyURL), Issuer: testIssuer,
		ClientIDs: oauthflow.New(clientidtest.Options(t, c.server, c.host), hydraAdmin, settings),
	})
	lis := listen(t, layout.PolicyPort)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)
	if envvar.KratosHookURL.Value() != "" {
		startHookClient(t)
	}
	startSmokescreen(t)
	waitForHydra(t)
	waitForEnvoy(t, "/identity/health/ready")
	return turnstile
}

// metadataAuthorization은 c의 인가 코드 + PKCE 요청 하나다. scope는 공백으로 구분한 요청 scope, resources는 요청 resource다.
type metadataAuthorization struct {
	clientID, redirectURI, verifier, challenge, scope string
	resources                                         []string
}

// newMetadataAuthorization은 clientID가 redirectURI로 받는 mcp:read offline_access 인가 요청을 resource mcpResource와 새 PKCE
// 값으로 준비한다.
func newMetadataAuthorization(t *testing.T, clientID, redirectURI string) metadataAuthorization {
	t.Helper()
	verifier, challenge := pkce(t)
	return metadataAuthorization{clientID: clientID, redirectURI: redirectURI, verifier: verifier, challenge: challenge,
		scope: "mcp:read offline_access", resources: []string{mcpResource}}
}

func (a metadataAuthorization) url() string {
	return envoyURL + "/oauth2/auth?" + url.Values{
		"client_id": {a.clientID}, "response_type": {"code"}, "redirect_uri": {a.redirectURI}, "state": {"state-12345678"},
		"scope": {a.scope}, "code_challenge": {a.challenge}, "code_challenge_method": {"S256"}, "resource": a.resources,
	}.Encode()
}

// tokenForm은 a의 인가 응답 code를 토큰으로 바꾸는 토큰 요청 본문이다.
func (a metadataAuthorization) tokenForm(code string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.redirectURI},
		"client_id": {a.clientID}, "code_verifier": {a.verifier}}
}

// location은 b로 a의 인가 요청을 보내 subject의 로그인과 인가를 Hydra 관리 API로 수락하고, 마지막 인가 응답의 Location이다.
func (a metadataAuthorization) location(t *testing.T, b *browser, subject string) string {
	t.Helper()
	login := locationQuery(t, redirected(t, b, a.url())).Get("login_challenge")
	require.NotEmpty(t, login)
	accepted := hydraAccept(t, "login", login, `{"subject":"`+subject+`"}`)
	consent := locationQuery(t, redirected(t, b, accepted)).Get("consent_challenge")
	require.NotEmpty(t, consent)
	final := hydraAccept(t, "consent", consent, `{"grant_scope":["mcp:read","offline_access"]}`)
	resp := b.do(t, "GET", final, nil, "")
	require.Equal(t, 303, resp.status, "인가 응답 %d %s", resp.status, resp.body)
	return resp.header.Get("Location")
}

// locationQuery는 주소 location의 쿼리다.
func locationQuery(t *testing.T, location string) url.Values {
	t.Helper()
	u, err := url.Parse(location)
	require.NoError(t, err, "Location %q", location)
	return u.Query()
}

// tokenRequest는 토큰 엔드포인트에 form을 보낸 응답이다.
func tokenRequest(t *testing.T, form url.Values) reply {
	t.Helper()
	return sendForm(t, http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, form)
}

// sendForm은 header를 붙여 토큰 엔드포인트에 form을 보낸 응답이다.
func sendForm(t *testing.T, header http.Header, form url.Values) reply {
	t.Helper()
	return send(t, "POST", "/oauth2/token", header, form.Encode())
}

// codeOf는 인가 응답 주소 location이 prefix 뒤에 ?로 이어질 때 그 쿼리의 code다.
func codeOf(t *testing.T, location, prefix string) string {
	t.Helper()
	require.True(t, strings.HasPrefix(location, prefix+"?"), "Location %q", location)
	u, err := url.Parse(location)
	require.NoError(t, err)
	require.Equal(t, testIssuer, u.Query().Get("iss"), "Location %q", location)
	require.NotEmpty(t, u.Query().Get("code"), "Location %q", location)
	return u.Query().Get("code")
}
