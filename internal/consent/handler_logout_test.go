package consent_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

const idTokenHintRequiredJSON = `{"error":{"id":"id_token_hint_required","code":400,"status":"Bad Request",` +
	`"reason":"로그아웃 요청에 id_token_hint가 필요합니다."}}`

const logoutNotAllowedJSON = `{"error":{"id":"logout_not_allowed","code":403,"status":"Forbidden",` +
	`"reason":"이 클라이언트는 로그아웃을 시작할 수 없습니다."}}`

// fakeLogouts는 Hydra 관리 API의 로그아웃 요청 조회, 수락, 거부 자리다. 받은 수락·거부를 "accept l1"처럼 actions에 남긴다.
type fakeLogouts struct {
	mu       sync.Mutex
	requests map[string]string // logout_challenge → 로그아웃 요청 본문(없으면 404). 거부하면 지운다
	status   int               // 0이 아니면 조회에 이 상태와, Hydra가 이미 처리한 요청에 주는 본문으로 답한다
	put      int               // 0이 아니면 수락·거부에 이 상태로 답한다
	accepted string            // 비어 있지 않으면 수락에 이 본문으로 답한다
	actions  []string
}

func (f *fakeLogouts) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	challenge := r.URL.Query().Get("logout_challenge")
	action, isPut := strings.CutPrefix(r.URL.Path, "/admin/oauth2/auth/requests/logout/")
	body, found := f.requests[challenge]
	switch {
	case isPut && r.Method == http.MethodPut:
		f.actions = append(f.actions, action+" "+challenge)
		f.answerPut(w, action, challenge)
	case r.Method != http.MethodGet || r.URL.Path != "/admin/oauth2/auth/requests/logout":
		w.WriteHeader(http.StatusNotFound)
	case f.status != 0:
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, `{"redirect_to":"https://elsewhere.example.com/handled"}`)
	case !found:
		w.WriteHeader(http.StatusNotFound)
	default:
		_, _ = io.WriteString(w, body)
	}
}

// answerPut은 challenge의 로그아웃 요청을 action(accept, reject)한 응답이다.
func (f *fakeLogouts) answerPut(w http.ResponseWriter, action, challenge string) {
	switch {
	case f.put != 0:
		w.WriteHeader(f.put)
	case action == "reject":
		delete(f.requests, challenge)
		w.WriteHeader(http.StatusNoContent)
	case f.accepted != "":
		_, _ = io.WriteString(w, f.accepted)
	default:
		_, _ = io.WriteString(w, `{"redirect_to":"`+logoutVerifierURL(challenge)+`"}`)
	}
}

func (f *fakeLogouts) taken() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	got := f.actions
	f.actions = nil
	return got
}

// logoutRequestJSON은 challenge l1, subject identity-1, sid sid-1인 로그아웃 요청 본문이다. rpInitiated이면 클라이언트 client-1이
// id_token_hint로 시작한 요청이다.
func logoutRequestJSON(rpInitiated bool) string {
	client := ""
	if rpInitiated {
		client = `,"client":{"client_id":"client-1","post_logout_redirect_uris":["https://app.example.com/signed-out"]}`
	}
	return `{"challenge":"l1","subject":"identity-1","sid":"sid-1","rp_initiated":` + boolString(rpInitiated) +
		`,"request_url":"/oauth2/sessions/logout"` + client + `}`
}

// logoutVerifierURL은 Hydra가 challenge의 로그아웃 요청을 수락하고 반환하는 redirect_to다.
func logoutVerifierURL(challenge string) string {
	return "https://auth.example.com/oauth2/sessions/logout?logout_verifier=v-" + challenge
}

// rpLogouts는 l1이 클라이언트가 id_token_hint로 시작한 로그아웃 요청인 Hydra 자리다.
func rpLogouts() *fakeLogouts {
	return &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(true)}}
}

// urlClientLogouts는 l1이 client_id가 https 주소인 클라이언트가 id_token_hint로 시작한 로그아웃 요청인 Hydra 자리다.
func urlClientLogouts() *fakeLogouts {
	return &fakeLogouts{requests: map[string]string{"l1": strings.Replace(logoutRequestJSON(true),
		`"client_id":"client-1"`, `"client_id":"https://app.example.com/client.json","owner":"`+oauthflow.Owner+`"`, 1)}}
}

// logout은 f를 Hydra로 쓰는 Service에 GET /consent/logout<query>를 보낸다.
func logout(t *testing.T, f http.Handler, query string) result {
	t.Helper()
	return request(t, "GET", newTestService(t, f, "")+"/consent/logout"+query, nil, "")
}

func TestLogout(t *testing.T) {
	t.Run("클라이언트가 id_token_hint로 시작한 로그아웃 요청은 한 번 수락하고 Hydra가 반환한 redirect_to로 303 응답한다", func(t *testing.T) {
		f := rpLogouts()
		resp := logout(t, f, "?logout_challenge=l1")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, logoutVerifierURL("l1"), resp.location)
		require.Equal(t, []string{"accept l1"}, f.taken())
	})
	t.Run("주소에 이동할 곳을 가리키는 값이 붙어 있어도 Hydra가 반환한 redirect_to로만 303 응답한다", func(t *testing.T) {
		f := rpLogouts()
		resp := logout(t, f, "?"+url.Values{
			"logout_challenge": {"l1"}, "redirect_to": {"https://elsewhere.example.com/a"},
			"post_logout_redirect_uri": {"https://elsewhere.example.com/b"}, "return_to": {"https://elsewhere.example.com/c"},
		}.Encode())
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, logoutVerifierURL("l1"), resp.location)
		require.Equal(t, []string{"accept l1"}, f.taken())
	})
	t.Run("같은 logout_challenge로 다시 요청하면 Hydra가 그 요청을 돌려주는 동안은 다시 수락하고 같은 redirect_to로 응답한다", func(t *testing.T) {
		f := rpLogouts()
		address := newTestService(t, f, "") + "/consent/logout?logout_challenge=l1"
		first, second := request(t, "GET", address, nil, ""), request(t, "GET", address, nil, "")
		require.Equal(t, 303, first.status, "첫 응답 %+v", first)
		require.Equal(t, first, second, "두 번째 응답")
		require.Equal(t, []string{"accept l1", "accept l1"}, f.taken())
	})
	t.Run("id_token_hint 없이 시작한 로그아웃 요청은 거부하고 이동 없이 400 id_token_hint_required로 응답한다", func(t *testing.T) {
		f := &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(false)}}
		resp := logout(t, f, "?logout_challenge=l1")
		require.Equal(t, 400, resp.status, "응답 %+v", resp)
		require.Empty(t, resp.location)
		require.Equal(t, idTokenHintRequiredJSON, resp.body)
		require.Equal(t, []string{"reject l1"}, f.taken())
	})
	t.Run("거부한 로그아웃 요청을 다시 요청하면 404 invalid_logout_challenge로 응답하고 다시 수락·거부하지 않는다", func(t *testing.T) {
		f := &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(false)}}
		address := newTestService(t, f, "") + "/consent/logout?logout_challenge=l1"
		request(t, "GET", address, nil, "")
		f.taken()
		resp := request(t, "GET", address, nil, "")
		require.Equal(t, 404, resp.status, "응답 %+v", resp)
		require.Contains(t, resp.body, `"id":"invalid_logout_challenge"`)
		require.Empty(t, f.taken())
	})
	t.Run("rp_initiated가 없는 로그아웃 요청은 id_token_hint 없이 시작한 요청처럼 거부한다", func(t *testing.T) {
		f := &fakeLogouts{requests: map[string]string{"l1": `{"challenge":"l1","subject":"identity-1","sid":"sid-1"}`}}
		resp := logout(t, f, "?logout_challenge=l1")
		require.Equal(t, 400, resp.status, "응답 %+v", resp)
		require.Equal(t, []string{"reject l1"}, f.taken())
	})
}

func TestLogoutErrors(t *testing.T) {
	for _, query := range []string{"", "?logout_challenge=", "?consent_challenge=l1"} {
		t.Run("logout_challenge가 없거나 빈 값인 요청 "+query+"는 Hydra를 호출하지 않고 400 invalid_logout_challenge로 응답한다", func(t *testing.T) {
			f := &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(true)}, status: 500}
			resp := logout(t, f, query)
			require.Equal(t, 400, resp.status, "응답 %+v", resp)
			require.Contains(t, resp.body, `"id":"invalid_logout_challenge","code":400`)
			require.Empty(t, resp.location)
			require.Empty(t, f.taken())
		})
	}
	t.Run("Hydra가 알 수 없는 logout_challenge는 404 invalid_logout_challenge로 응답한다", func(t *testing.T) {
		f := rpLogouts()
		resp := logout(t, f, "?logout_challenge=unknown")
		require.Equal(t, 404, resp.status, "응답 %+v", resp)
		require.Contains(t, resp.body, `"id":"invalid_logout_challenge","code":404`)
		require.Empty(t, f.taken())
	})
	t.Run("Hydra가 이미 처리한 로그아웃 요청에 410과 redirect_to로 답하면 그 주소로 보내지 않고 410 invalid_logout_challenge로 응답한다", func(t *testing.T) {
		f := &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(true)}, status: 410}
		resp := logout(t, f, "?logout_challenge=l1")
		require.Equal(t, 410, resp.status, "응답 %+v", resp)
		require.Empty(t, resp.location)
		require.Equal(t, `{"error":{"id":"invalid_logout_challenge","code":410,"status":"Gone","reason":"로그아웃 요청을 찾을 수 없습니다."}}`, resp.body)
		require.Empty(t, f.taken())
	})
	for _, method := range []string{"PUT", "DELETE", "PATCH"} {
		t.Run(method+" 요청은 405로 응답하고 수락·거부하지 않는다", func(t *testing.T) {
			f := rpLogouts()
			resp := request(t, method, newTestService(t, f, "")+"/consent/logout?logout_challenge=l1", nil, "")
			require.Equal(t, 405, resp.status, "응답 %+v", resp)
			require.Empty(t, resp.location)
			require.Empty(t, f.taken())
		})
	}
}
