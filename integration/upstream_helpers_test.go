//go:build integration

package integration

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 로그인 제출의 flow 값마다 기록용 Kratos가 돌려주는 본문 (rejected는 400으로 답한다).
var loginResponses = map[string]string{
	"identity": `{"session_token":"t","session":{"identity":{"id":"identity-1"}}}`,
	"big":      `{"session":{"identity":{"id":"identity-big"}},"padding":"` + strings.Repeat("p", 300_000) + `"}`,
	"huge":     `{"session":{"identity":{"id":"identity-huge"}},"padding":"` + strings.Repeat("p", 3_000_000) + `"}`,
	"text":     "not json",
	"rejected": `{"session":{"identity":{"id":"identity-rejected"}}}`,
}

// received는 기록용 서버가 받은 요청이다.
type received struct {
	method, uri, contentLength, transferEncoding, body string
	host                                               string
	header                                             http.Header
}

// upstream은 기록용 Kratos·Hydra·인가 서비스다. Envoy의 상태 검사 요청(User-Agent: Envoy/HC)은 기록하지 않고, unhealthy를 켜면
// layout.AlivePath에 503으로 응답한다. 인가 서비스가 Envoy를 거치지 않고 보낸 layout.ReadyPath 요청(X-Forwarded-For가 없음)은
// 기록하지 않고 readyChecks로 세며, unready를 켜면 503으로 응답한다. hook-client의 토큰 요청(KRATOS_HOOK_CLIENT_ID의
// client_credentials 요청)은 기록하지 않고 token이 있으면 token이, 없으면 503으로 응답한다.
type upstream struct {
	mu          sync.Mutex
	requests    []received
	unhealthy   atomic.Bool
	unready     atomic.Bool
	readyChecks atomic.Int64
	token       atomic.Pointer[http.HandlerFunc]
}

func (u *upstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if u.unrecorded(w, r) {
		return
	}
	body, _ := io.ReadAll(r.Body)
	u.mu.Lock()
	u.requests = append(u.requests, received{
		r.Method, r.RequestURI, r.Header.Get("Content-Length"), strings.Join(r.TransferEncoding, ","), string(body),
		r.Host, r.Header,
	})
	u.mu.Unlock()
	switch r.URL.Path {
	case "/cookie":
		w.Header().Add("Set-Cookie", "a=1; Path=/; HttpOnly")
		w.Header().Add("Set-Cookie", "b=2; Path=/")
	case "/redirect":
		w.Header().Set("Location", "https://app.example.com/login?flow=f1")
		w.WriteHeader(http.StatusSeeOther)
		return
	case "/slow":
		time.Sleep(16 * time.Second)
	case "/self-service/login":
		if body, ok := loginResponses[r.URL.Query().Get("flow")]; ok {
			if r.URL.Query().Get("flow") == "rejected" {
				w.WriteHeader(http.StatusBadRequest)
			}
			_, _ = w.Write([]byte(body))
			return
		}
	case "/sessions/whoami":
		switch r.Header.Get("X-Session-Token") {
		case "recovery":
			_, _ = w.Write([]byte(`{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"code_recovery"}]}`))
			return
		case "slow":
			time.Sleep(16 * time.Second)
		case "guest-slow":
			time.Sleep(14500 * time.Millisecond)
			fallthrough
		case "guest":
			_, _ = w.Write([]byte(`{"identity":{"id":"guest-1","schema_id":"guest","traits":{"handle":"g1@guest.invalid","name":"민수"}},"authentication_methods":[{"method":"password"}]}`))
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"upstream":true}`))
}

// unrecorded는 기록하지 않는 요청(unhealthy일 때의 상태 검사 경로, Envoy의 상태 검사 요청, 인가 서비스의 준비 확인,
// hook-client의 토큰 요청)에 응답하고 응답했는지 답한다.
func (u *upstream) unrecorded(w http.ResponseWriter, r *http.Request) bool {
	switch {
	case r.URL.Path == layout.AlivePath && u.unhealthy.Load():
		w.WriteHeader(http.StatusServiceUnavailable)
	case r.URL.Path == layout.ReadyPath && r.Header.Get("X-Forwarded-For") == "":
		u.readyChecks.Add(1)
		if u.unready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	case r.UserAgent() == "Envoy/HC":
	case hookTokenRequest(r):
		u.serveToken(w, r)
	default:
		return false
	}
	return true
}

// hookTokenRequest는 r이 hook-client의 토큰 요청인지 답한다. 본문은 다시 읽을 수 있게 돌려 둔다.
func hookTokenRequest(r *http.Request) bool {
	if r.URL.Path != layout.HydraTokenPath || r.Method != http.MethodPost {
		return false
	}
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	form, _ := url.ParseQuery(string(body))
	return form.Get("grant_type") == "client_credentials" && form.Get("client_id") == envvar.KratosHookClientID.Value()
}

// serveToken은 hook-client의 토큰 요청에 token으로, token이 없으면 503으로 응답한다.
func (u *upstream) serveToken(w http.ResponseWriter, r *http.Request) {
	if token := u.token.Load(); token != nil {
		(*token)(w, r)
		return
	}
	w.WriteHeader(http.StatusServiceUnavailable)
}

// take는 지금까지 받은 요청을 돌려주고 비운다.
func (u *upstream) take() []received {
	u.mu.Lock()
	defer u.mu.Unlock()
	got := u.requests
	u.requests = nil
	return got
}

// serve는 127.0.0.1:port에서 handler로 답하는 HTTP 서버를 띄우고 반환한다. 테스트가 끝나면 닫는다.
func serve(t *testing.T, port int, handler http.Handler) *http.Server {
	t.Helper()
	server := &http.Server{Handler: handler}
	lis := listen(t, port)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(func() { _ = server.Close() })
	return server
}
