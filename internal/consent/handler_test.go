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

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// fakeOry는 Hydra 관리 API, Kratos 관리 API, Kratos 공개 API의 whoami 자리의 서버다.
type fakeOry struct {
	mu       sync.Mutex
	requests map[string]string // consent_challenge → 승인 요청 본문(없으면 404)
	status   int               // 0이 아니면 승인 요청 조회에 이 상태로 답한다
	sessions map[string]string // X-Session-Token이나 Cookie 값 → identity id
	identity string            // identity-1의 본문(비어 있으면 identityJSON)
	idStatus int               // 0이 아니면 identity-1 조회에 이 상태로 답한다
	puts     []put             // 받은 수락·거부
}

type put struct {
	action string
	body   map[string]any
}

// 승인 서비스가 답하는 오류 본문.
const (
	invalidBodyJSON = `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request",` +
		`"reason":"요청 본문을 읽을 수 없습니다."}}`
	forbiddenJSON = `{"error":{"id":"consent_forbidden","code":403,"status":"Forbidden",` +
		`"reason":"이 세션으로는 승인 요청을 처리할 수 없습니다."}}`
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
		key := r.Header.Get("X-Session-Token")
		if key == "" {
			key = r.Header.Get("Cookie")
		}
		id, ok := f.sessions[key]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"identity":{"id":"`+id+`"}}`)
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

func (f *fakeOry) taken() []put {
	f.mu.Lock()
	defer f.mu.Unlock()
	got := f.puts
	f.puts = nil
	return got
}

// consentRequestJSON은 challenge c1, subject identity-1, scope openid offline_access, audience app-api인 승인 요청 본문이다.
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
	ory := httptest.NewServer(f)
	t.Cleanup(ory.Close)
	service := httptest.NewServer(consent.New(uiURL, consent.Upstreams{HydraAdmin: ory.URL, KratosAdmin: ory.URL, KratosPublic: ory.URL}).Handler())
	t.Cleanup(service.Close)
	return service.URL
}

type result struct {
	status   int
	location string
	body     string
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

func TestStart(t *testing.T) {
	for _, c := range []struct {
		name              string
		skip, skipConsent bool
	}{{"skip_consent 클라이언트", false, true}, {"Hydra가 skip으로 답한", true, false}} {
		t.Run(c.name+"의 승인 요청은 요청한 scope, audience와 identity 클레임으로 수락하고 redirect_to로 303 응답한다", func(t *testing.T) {
			f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(c.skip, c.skipConsent)}}
			resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://auth.example.com/oauth2/auth?accept=1", resp.location)
			assertAccepted(t, f.taken())
		})
	}
	t.Run("승인이 필요한 승인 요청은 CONSENT_UI_URL이 있으면 consent_challenge를 붙인 그 주소로 303 응답하고 수락·거부하지 않는다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}}
		resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent?lang=ko")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, "https://app.example.com/consent?consent_challenge=c1&lang=ko", resp.location)
		require.Empty(t, f.taken())
	})
	t.Run("승인이 필요한 승인 요청은 CONSENT_UI_URL이 없으면 access_denied로 거부하고 redirect_to로 303 응답한다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}}
		resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
		puts := f.taken()
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, "https://auth.example.com/oauth2/auth?reject=1", resp.location)
		require.Len(t, puts, 1, "수락·거부")
		require.Equal(t, "reject", puts[0].action)
		require.Equal(t, "access_denied", puts[0].body["error"])
	})
}

func TestStartErrors(t *testing.T) {
	t.Run("consent_challenge가 없으면 Hydra를 호출하지 않고 400 invalid_consent_challenge로 응답한다", func(t *testing.T) {
		resp := request(t, "GET", newTestService(t, &fakeOry{}, "")+"/consent", nil, "")
		require.Equal(t, 400, resp.status, "응답 %+v", resp)
		require.Contains(t, resp.body, `"id":"invalid_consent_challenge","code":400`)
	})
	for _, status := range []int{404, 410} {
		t.Run("Hydra가 승인 요청 조회에 "+http.StatusText(status)+"로 답하면 그 상태의 invalid_consent_challenge로 응답한다", func(t *testing.T) {
			resp := request(t, "GET", newTestService(t, &fakeOry{status: status}, "")+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, status, resp.status, "응답 %+v", resp)
			require.Contains(t, resp.body, `"id":"invalid_consent_challenge"`)
		})
	}
	t.Run("Hydra가 500으로 답하면 502로 응답한다", func(t *testing.T) {
		resp := request(t, "GET", newTestService(t, &fakeOry{status: 500}, "")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Equal(t, unavailableJSON, resp.body)
	})
	t.Run("Hydra가 승인 요청으로 읽을 수 없는 본문으로 답하면 수락·거부하지 않고 502로 응답한다", func(t *testing.T) {
		ory := &fakeOry{requests: map[string]string{"c1": `{"challenge":"c1","subject":["identity-1"]}`}}
		resp := request(t, "GET", newTestService(t, ory, "")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Equal(t, unavailableJSON, resp.body)
		require.Empty(t, ory.taken())
	})
	t.Run("Hydra에 닿지 않으면 502로 응답한다", func(t *testing.T) {
		closed := httptest.NewServer(http.NotFoundHandler())
		closed.Close()
		service := httptest.NewServer(consent.New("", consent.Upstreams{HydraAdmin: closed.URL, KratosAdmin: closed.URL, KratosPublic: closed.URL}).Handler())
		t.Cleanup(service.Close)
		resp := request(t, "GET", service.URL+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Equal(t, unavailableJSON, resp.body)
	})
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

func TestDecide(t *testing.T) {
	newFake := func() *fakeOry {
		return &fakeOry{
			requests: map[string]string{"c1": consentRequestJSON(false, false)},
			sessions: map[string]string{"ory_kratos_session=me": "identity-1", "ory_kratos_session=other": "identity-2", "st-me": "identity-1"},
		}
	}
	t.Run("subject의 쿠키 세션으로 수락하면 클레임과 함께 수락하고 200 redirect_to로 응답한다", func(t *testing.T) {
		f := newFake()
		resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"redirect_to":"https://auth.example.com/oauth2/auth?accept=1"}`, resp.body)
		assertAccepted(t, f.taken())
	})
	t.Run("subject의 세션 토큰으로 거부하면 access_denied로 거부하고 200 redirect_to로 응답한다", func(t *testing.T) {
		f := newFake()
		resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader("X-Session-Token", "st-me"), `{"consent_challenge":"c1","accept":false}`)
		puts := f.taken()
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Len(t, puts, 1, "수락·거부")
		require.Equal(t, "reject", puts[0].action)
		require.Equal(t, "access_denied", puts[0].body["error"])
	})
	for _, c := range []struct{ name, header, value string }{
		{"다른 identity의 세션", "Cookie", "ory_kratos_session=other"},
		{"끝난 세션", "Cookie", "ory_kratos_session=gone"},
		{"세션 없는 요청", "", ""},
	} {
		t.Run(c.name+"으로 보낸 수락은 수락·거부하지 않고 403 consent_forbidden으로 응답한다", func(t *testing.T) {
			f := newFake()
			resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader(c.header, c.value), `{"consent_challenge":"c1","accept":true}`)
			require.Equal(t, 403, resp.status, "응답 %+v", resp)
			require.Equal(t, forbiddenJSON, resp.body)
			require.Empty(t, f.taken())
		})
	}
	for _, c := range []struct{ name, contentType, body string }{
		{"accept가 없는 본문", "application/json", `{"consent_challenge":"c1"}`},
		{"consent_challenge가 없는 본문", "application/json", `{"accept":true}`},
		{"JSON이 아닌 본문", "application/json", `consent_challenge=c1`},
		{"Content-Type이 JSON이 아닌 요청", "text/plain", `{"consent_challenge":"c1","accept":true}`},
	} {
		t.Run(c.name+"은 400 invalid_request_body로 응답한다", func(t *testing.T) {
			f := newFake()
			header := http.Header{"Content-Type": {c.contentType}, "Cookie": {"ory_kratos_session=me"}}
			resp := request(t, "POST", newTestService(t, f, "")+"/consent", header, c.body)
			require.Equal(t, 400, resp.status, "응답 %+v", resp)
			require.Equal(t, invalidBodyJSON, resp.body)
			require.Empty(t, f.taken())
		})
	}
}

// assertRejected는 puts가 access_denied로 거부한 것 하나뿐인지(수락하지 않았는지) 검사한다.
func assertRejected(t *testing.T, puts []put) {
	t.Helper()
	require.Len(t, puts, 1, "수락·거부")
	require.Equal(t, "reject", puts[0].action)
	require.Equal(t, "access_denied", puts[0].body["error"])
}

func TestAcceptAccount(t *testing.T) {
	inactive := strings.Replace(identityJSON, `"state":"active"`, `"state":"inactive"`, 1)
	noState := strings.Replace(identityJSON, `"state":"active",`, ``, 1)
	accounts := []struct {
		name     string
		identity string
		idStatus int
	}{
		{"state가 inactive인 identity", inactive, 0},
		{"state가 없는 identity", noState, 0},
		{"Kratos에 없는(404) identity", "", http.StatusNotFound},
	}
	for _, c := range accounts {
		t.Run(c.name+"의 skip_consent 승인 요청은 수락하지 않고 access_denied로 거부한 뒤 redirect_to로 303 응답한다", func(t *testing.T) {
			f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, true)}, identity: c.identity, idStatus: c.idStatus}
			resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://auth.example.com/oauth2/auth?reject=1", resp.location)
			assertRejected(t, f.taken())
		})
		t.Run(c.name+"의 세션으로 보낸 수락은 수락하지 않고 access_denied로 거부한 뒤 200 redirect_to로 응답한다", func(t *testing.T) {
			f := &fakeOry{
				requests: map[string]string{"c1": consentRequestJSON(false, false)},
				sessions: map[string]string{"ory_kratos_session=me": "identity-1"},
				identity: c.identity, idStatus: c.idStatus,
			}
			resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			require.Equal(t, `{"redirect_to":"https://auth.example.com/oauth2/auth?reject=1"}`, resp.body)
			assertRejected(t, f.taken())
		})
	}
	for _, status := range []int{401, 500, 503} {
		t.Run("Kratos가 identity 조회에 "+http.StatusText(status)+"로 답하면 수락·거부하지 않고 502로 응답한다", func(t *testing.T) {
			f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, true)}, idStatus: status}
			resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, 502, resp.status, "응답 %+v", resp)
			require.Equal(t, unavailableJSON, resp.body)
			require.Empty(t, f.taken())
		})
	}
}

func TestDescribe(t *testing.T) {
	f := &fakeOry{
		requests: map[string]string{"c1": consentRequestJSON(false, false)},
		sessions: map[string]string{"ory_kratos_session=me": "identity-1", "ory_kratos_session=other": "identity-2"},
	}
	address := newTestService(t, f, "") + "/consent/request?consent_challenge=c1"
	t.Run("subject의 세션에는 클라이언트 id와 이름, 요청한 scope와 audience만 반환한다", func(t *testing.T) {
		resp := request(t, "GET", address, http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
		want := `{"client_id":"client-1","client_name":"앱","requested_access_token_audience":["app-api"],"requested_scope":["openid","offline_access"]}`
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, want, resp.body)
	})
	t.Run("다른 identity의 세션에는 403 consent_forbidden으로 응답한다", func(t *testing.T) {
		resp := request(t, "GET", address, http.Header{"Cookie": {"ory_kratos_session=other"}}, "")
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
		require.Equal(t, forbiddenJSON, resp.body)
	})
}

func TestHealth(t *testing.T) {
	t.Run("GET /health/ready에 200으로 응답한다", func(t *testing.T) {
		resp := request(t, "GET", newTestService(t, &fakeOry{}, "")+"/health/ready", nil, "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"status":"ok"}`, resp.body)
	})
}

func TestUIURLFromEnv(t *testing.T) {
	for _, value := range []string{"", "https://app.example.com/consent?lang=ko", "http://127.0.0.1:3000/consent"} {
		t.Run("CONSENT_UI_URL="+value+"이면 그 값을 반환한다", func(t *testing.T) {
			t.Setenv("CONSENT_UI_URL", value)
			got, err := consent.UIURLFromEnv()
			require.NoError(t, err)
			require.Equal(t, value, got)
		})
	}
	for _, value := range []string{"/consent", "ftp://app.example.com/consent", "https://", "app.example.com/consent"} {
		t.Run("CONSENT_UI_URL="+value+"이면 이름과 값을 담은 오류를 반환한다", func(t *testing.T) {
			t.Setenv("CONSENT_UI_URL", value)
			_, err := consent.UIURLFromEnv()
			require.Error(t, err)
			require.Equal(t, `CONSENT_UI_URL가 http, https 주소가 아님: "`+value+`"`, err.Error())
		})
	}
}

// refusal은 apierror 목록의 오류 entry를 받는 요청 하나와 그 응답이다.
type refusal struct {
	entry, name string
	send        func(t *testing.T) result
	status      int
	body        string
}

// refusals는 승인 서비스가 답하는 오류마다 그 오류를 받는 요청이다.
var refusals = []refusal{
	{"InvalidRequestBody", "JSON이 아닌 승인 결정", func(t *testing.T) result {
		return request(t, "POST", newTestService(t, &fakeOry{}, "")+"/consent", jsonHeader(), `consent_challenge=c1`)
	}, 400, invalidBodyJSON},
	{"Unavailable", "Hydra가 500으로 답할 때의 승인 요청", func(t *testing.T) result {
		return request(t, "GET", newTestService(t, &fakeOry{status: 500}, "")+"/consent?consent_challenge=c1", nil, "")
	}, 502, unavailableJSON},
	{"ConsentForbidden", "세션 없는 승인 결정", func(t *testing.T) result {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}}
		return request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader(), `{"consent_challenge":"c1","accept":true}`)
	}, 403, forbiddenJSON},
	{"InvalidConsentChallenge", "consent_challenge가 없는 승인 요청", func(t *testing.T) result {
		return request(t, "GET", newTestService(t, &fakeOry{}, "")+"/consent", nil, "")
	}, 400, `{"error":{"id":"invalid_consent_challenge","code":400,"status":"Bad Request","reason":"승인 요청을 찾을 수 없습니다."}}`},
	{"IdentityNotFound", "identity가 없는 subject의 리프레시 토큰 갱신", func(t *testing.T) result {
		server := httptest.NewServer(&fakeKratos{})
		t.Cleanup(server.Close)
		return request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
	}, 403, `{"error":{"id":"identity_not_found","code":403,"status":"Forbidden","reason":"토큰의 subject인 identity가 없습니다."}}`},
	{"IdentityInactive", "비활성 identity의 리프레시 토큰 갱신", func(t *testing.T) result {
		inactive := strings.Replace(identityJSON, `"state":"active"`, `"state":"inactive"`, 1)
		server := httptest.NewServer(&fakeKratos{identities: map[string]string{"identity-1": inactive}})
		t.Cleanup(server.Close)
		return request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
	}, 403, `{"error":{"id":"identity_inactive","code":403,"status":"Forbidden","reason":"토큰의 subject인 identity가 비활성 상태입니다."}}`},
}

func TestRefusals(t *testing.T) {
	for _, r := range refusals {
		t.Run(r.name+"은 "+r.entry+"의 상태와 본문으로 답한다", func(t *testing.T) {
			resp := r.send(t)
			require.Equal(t, r.status, resp.status, "응답 %+v", resp)
			require.Equal(t, r.body, resp.body)
		})
	}
	t.Run("승인 서비스가 답하는 apierror 목록의 오류마다 그 오류를 받는 요청이 있다", func(t *testing.T) {
		var entries []string
		for _, r := range refusals {
			entries = append(entries, r.entry)
		}
		require.ElementsMatch(t, apierror.Consent, entries)
	})
}
