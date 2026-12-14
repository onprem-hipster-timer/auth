package consent_test

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// fakeOry는 Hydra 관리 API, Kratos 관리 API, Kratos 공개 API의 whoami 자리의 서버다.
type fakeOry struct {
	mu       sync.Mutex
	requests map[string]string // consent_challenge → 인가 요청 본문(없으면 404)
	status   int               // 0이 아니면 인가 요청 조회에 이 상태로 답한다
	sessions map[string]string // X-Session-Token이나 Cookie 값 → identity id(또는 {로 시작하는 whoami 본문 전체)
	identity string            // identity-1의 본문(비어 있으면 identityJSON)
	idStatus int               // 0이 아니면 identity-1 조회에 이 상태로 답한다
	puts     []put             // 받은 수락·거부
}

type put struct {
	action string
	body   map[string]any
}

// 인가 서비스가 답하는 오류 본문.
const (
	invalidBodyJSON = `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request",` +
		`"reason":"요청 본문을 읽을 수 없습니다."}}`
	forbiddenJSON = `{"error":{"id":"consent_forbidden","code":403,"status":"Forbidden",` +
		`"reason":"이 세션으로는 인가 요청을 처리할 수 없습니다."}}`
	unavailableJSON = `{"detail":"Authentication service unavailable"}`
)

const identityJSON = `{"id":"identity-1","schema_id":"default","state":"active","traits":{"email":"me@example.com","name":"나"},` +
	`"verifiable_addresses":[{"value":"me@example.com","via":"email","verified":true}]}`

func (f *fakeOry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/sessions/whoami":
		f.whoami(w, r)
	case r.URL.Path == "/admin/identities/identity-1":
		switch {
		case f.idStatus != 0:
			w.WriteHeader(f.idStatus)
		case f.identity != "":
			_, _ = io.WriteString(w, f.identity)
		default:
			_, _ = io.WriteString(w, identityJSON)
		}
	case r.URL.Path == "/admin/oauth2/auth/requests/consent":
		body, ok := f.requests[r.URL.Query().Get("consent_challenge")]
		switch {
		case f.status != 0:
			w.WriteHeader(f.status)
		case !ok:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"Not Found"}`)
		default:
			_, _ = io.WriteString(w, body)
		}
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/admin/oauth2/auth/requests/consent/"):
		action := strings.TrimPrefix(r.URL.Path, "/admin/oauth2/auth/requests/consent/")
		var body map[string]any
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		f.puts = append(f.puts, put{action, body})
		_, _ = io.WriteString(w, `{"redirect_to":"https://auth.example.com/oauth2/auth?`+action+`=1"}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// aal2Required는 fakeOry의 sessions 값으로 쓰면 whoami가 Kratos와 같이 403 session_aal2_required로 답하는 세션이다.
const aal2Required = "aal2_required"

// whoami는 요청의 X-Session-Token이나 Cookie로 sessions의 세션을 답한다. 없으면 401이다.
func (f *fakeOry) whoami(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("X-Session-Token")
	if key == "" {
		key = r.Header.Get("Cookie")
	}
	id, ok := f.sessions[key]
	switch {
	case !ok:
		w.WriteHeader(http.StatusUnauthorized)
	case id == aal2Required:
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":{"id":"session_aal2_required","code":403}}`)
	case strings.HasPrefix(id, "{"):
		_, _ = io.WriteString(w, id)
	default:
		_, _ = io.WriteString(w, `{"identity":{"id":"`+id+`","schema_id":"default"}}`)
	}
}

func (f *fakeOry) taken() []put {
	f.mu.Lock()
	defer f.mu.Unlock()
	got := f.puts
	f.puts = nil
	return got
}

// consentRequestJSON은 challenge c1, subject identity-1, scope openid offline_access, audience app-api인 인가 요청 본문이다.
func consentRequestJSON(skip, skipConsent bool) string {
	return `{"challenge":"c1","subject":"identity-1","skip":` + boolString(skip) +
		`,"requested_scope":["openid","offline_access"],"requested_access_token_audience":["app-api"],` +
		`"client":{"client_id":"client-1","client_name":"앱","skip_consent":` + boolString(skipConsent) + `}}`
}

func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// newTestService는 f를 Hydra, Kratos로 쓰는 Service를 띄우고 그 주소를 반환한다.
func newTestService(t *testing.T, f http.Handler, uiURL string) string {
	t.Helper()
	return newTestServiceWith(t, f, uiURL, clientconfig.Default())
}

// newTestServiceWith는 newTestService와 같되 client_id가 https 주소인 클라이언트의 설정이 settings다.
func newTestServiceWith(t *testing.T, f http.Handler, uiURL string, settings clientconfig.Settings) string {
	t.Helper()
	ory := httptest.NewServer(f)
	t.Cleanup(ory.Close)
	s := consent.New(uiURL, consent.Upstreams{HydraAdmin: ory.URL, KratosAdmin: ory.URL, KratosPublic: ory.URL})
	s.ClientIDs = settings
	service := httptest.NewServer(s.Handler())
	t.Cleanup(service.Close)
	return service.URL
}

type result struct {
	status   int
	location string
	body     string
}

// unreachableService는 Hydra, Kratos 자리에 닫힌 주소를 쓰는 Service를 띄우고 그 주소를 반환한다.
func unreachableService(t *testing.T) string {
	t.Helper()
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	service := httptest.NewServer(consent.New("", consent.Upstreams{HydraAdmin: closed.URL, KratosAdmin: closed.URL, KratosPublic: closed.URL}).Handler())
	t.Cleanup(service.Close)
	return service.URL
}

func request(t *testing.T, method, address string, header http.Header, body string) result {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, strings.NewReader(body))
	require.NoError(t, err)
	if header != nil {
		req.Header = header
	}
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return result{resp.StatusCode, resp.Header.Get("Location"), string(data)}
}

// assertAccepted는 puts가 요청한 scope와 audience, identity-1의 클레임으로 수락한 것 하나인지 검사한다.
func assertAccepted(t *testing.T, puts []put) {
	t.Helper()
	want := `{"grant_access_token_audience":["app-api"],"grant_scope":["openid","offline_access"],"session":{` +
		`"access_token":{"email":"me@example.com","email_verified":true,"name":"나","schema_id":"default"},` +
		`"id_token":{"email":"me@example.com","email_verified":true,"name":"나","schema_id":"default"}}}`
	require.Len(t, puts, 1, "수락·거부")
	require.Equal(t, "accept", puts[0].action)
	got, _ := json.Marshal(puts[0].body, json.Deterministic(true))
	require.Equal(t, want, string(got), "수락 본문")
}

// jsonHeader는 Content-Type: application/json에 extra 헤더(이름, 값 쌍)를 더한 헤더다.
func jsonHeader(extra ...string) http.Header {
	h := http.Header{"Content-Type": {"application/json"}}
	for i := 0; i+1 < len(extra); i += 2 {
		if extra[i] != "" {
			h.Set(extra[i], extra[i+1])
		}
	}
	return h
}

func TestHealth(t *testing.T) {
	t.Run("GET /health/ready에 200으로 응답한다", func(t *testing.T) {
		resp := request(t, "GET", newTestService(t, &fakeOry{}, "")+"/health/ready", nil, "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"status":"ok"}`, resp.body)
	})
}
