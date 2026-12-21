package hooktoken

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// testSecret은 테스트 훅 클라이언트의 비밀 값이다.
const testSecret = "hook-secret-0123456789-abcdefghijklmnopqrstu"

// testClient는 config가 쓰는 훅 클라이언트 파일의 클라이언트 하나다.
const testClient = `{"client_id":"kratos-hook","client_secret":"` + testSecret + `","client_name":"Kratos web hook",` +
	`"grant_types":["client_credentials"],"response_types":["token"],"audience":["app-kratos-hook"],` +
	`"token_endpoint_auth_method":"client_secret_post"}`

// 테스트용 Hydra가 받는 요청.
const (
	deleteCall = "DELETE /admin/clients/kratos-hook"
	createCall = "POST /admin/clients"
	tokenCall  = "POST /oauth2/token"
)

// fakeHydra는 테스트용 Hydra다. 관리 API의 클라이언트 삭제와 생성, 공개 API의 토큰 엔드포인트에 답하고 받은 요청을 기록한다.
// 토큰은 요청마다 tok-<번호>를 expiresIn초 유효하게 발급하고, 등록된 클라이언트의 id와 비밀 값이 맞지 않으면 401 invalid_client로
// 답한다.
type fakeHydra struct {
	mu        sync.Mutex
	calls     []string
	created   []string
	forms     []url.Values
	basic     []bool
	known     string // 등록된 클라이언트(생성 본문). 비어 있으면 없다
	expiresIn int
	issued    int
	// adminStatus, tokenStatus가 0이 아니면 관리 API, 토큰 엔드포인트는 그 상태로만 답한다
	adminStatus, tokenStatus int
	// rejectClient가 true이면 토큰 엔드포인트는 invalid_client로만 답한다
	rejectClient bool
	// hangUp이 true이면 응답하지 않고 연결을 끊는다
	hangUp bool
	// tokenArrived는 토큰 요청이 올 때마다 알리고, gate가 있으면 닫힐 때까지 토큰 응답을 미룬다
	tokenArrived chan struct{}
	gate         chan struct{}
}

func newFakeHydra(expiresIn int) *fakeHydra {
	return &fakeHydra{expiresIn: expiresIn, tokenArrived: make(chan struct{}, 100)}
}

func (h *fakeHydra) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	h.mu.Lock()
	h.calls = append(h.calls, r.Method+" "+r.URL.Path)
	hangUp := h.hangUp
	h.mu.Unlock()
	if hangUp {
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close()
		return
	}
	if r.URL.Path == "/oauth2/token" {
		h.serveToken(w, r, body)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case h.adminStatus != 0:
		w.WriteHeader(h.adminStatus)
	case r.Method == http.MethodDelete && h.known == "":
		w.WriteHeader(http.StatusNotFound)
	case r.Method == http.MethodDelete:
		h.known = ""
		w.WriteHeader(http.StatusNoContent)
	default:
		h.known = string(body)
		h.created = append(h.created, string(body))
		w.WriteHeader(http.StatusCreated)
	}
}

func (h *fakeHydra) serveToken(w http.ResponseWriter, r *http.Request, body []byte) {
	h.tokenArrived <- struct{}{}
	h.mu.Lock()
	gate := h.gate
	h.mu.Unlock()
	if gate != nil {
		<-gate
	}
	form, _ := url.ParseQuery(string(body))
	_, _, basic := r.BasicAuth()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.forms = append(h.forms, form)
	h.basic = append(h.basic, basic)
	switch {
	case h.tokenStatus != 0:
		w.WriteHeader(h.tokenStatus)
	case h.rejectClient || h.known != testClient || form.Get("client_secret") != testSecret:
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"Client authentication failed."}`))
	default:
		h.issued++
		_, _ = w.Write([]byte(`{"access_token":"tok-` + strconv.Itoa(h.issued) + `","token_type":"bearer","expires_in":` +
			strconv.Itoa(h.expiresIn) + `}`))
	}
}

// take는 지금까지 받은 요청을 돌려주고 비운다.
func (h *fakeHydra) take() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	got := h.calls
	h.calls = nil
	return got
}

// set은 h의 응답 설정을 바꾼다.
func (h *fakeHydra) set(change func(h *fakeHydra)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	change(h)
}

// clock은 테스트가 옮기는 시계다.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// newTokens는 h를 Hydra 공개 API와 관리 API로 쓰고 시계를 테스트가 옮기는 Tokens다. 테스트가 끝나면 h의 서버를 닫는다.
func newTokens(t *testing.T, h *fakeHydra) (*Tokens, *clock) {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	tokens, err := New([]byte("[" + testClient + "]"))
	require.NoError(t, err)
	tokens.publicURL, tokens.adminURL = server.URL, server.URL
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	tokens.now = c.now
	return tokens, c
}
