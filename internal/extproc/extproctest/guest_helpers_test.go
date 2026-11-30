package extproctest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// newGuestStreams는 sv를 siteverify로 쓰고 게스트 규칙을 켠 Server를 띄운다.
func newGuestStreams(t *testing.T, sv *siteverify, limiter *policy.Rules) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	server := &extproc.Server{Courier: &fakeCourier{}}
	if limiter != nil {
		server.Rules = *limiter
	}
	server.Rules.Guest = &policy.Guest{SchemaID: "guest", Turnstile: newTurnstile(t, sv, testSecret)}
	return streams(t, server)
}

func assertGuestVerificationFailed(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, policy.Response{Status: http.StatusForbidden, Body: `{"error":{"id":"guest_verification_failed","code":403,` +
		`"status":"Forbidden","reason":"확인을 통과하지 못했습니다. 다시 시도하세요."}}`})
}

// siteverify는 Turnstile siteverify 자리의 서버다. 받은 요청을 기록하고 정한 상태와 본문으로 답한다.
type siteverify struct {
	mu       sync.Mutex
	requests []siteverifyRequest
	status   int    // 0이면 200
	body     string // 비면 {"success":true}
	delay    time.Duration
}

func (s *siteverify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	s.mu.Lock()
	s.requests = append(s.requests, siteverifyRequest{r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.PostForm})
	status, body, delay := s.status, s.body, s.delay
	s.mu.Unlock()
	time.Sleep(delay)
	if status == http.StatusFound {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
		return
	}
	if status != 0 {
		w.WriteHeader(status)
	}
	if body == "" {
		body = `{"success":true}`
	}
	_, _ = w.Write([]byte(body))
}

func (s *siteverify) calls() []siteverifyRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]siteverifyRequest(nil), s.requests...)
}

type siteverifyRequest struct {
	method, path, contentType string
	form                      url.Values
}

const testSecret = "test-secret"

// newTurnstile은 sv를 siteverify로 쓰는 Client다.
func newTurnstile(t *testing.T, sv *siteverify, secret string) *turnstile.Client {
	t.Helper()
	server := httptest.NewServer(sv)
	t.Cleanup(server.Close)
	return turnstile.New(server.URL+"/turnstile/v0/siteverify", secret)
}

// assertNoSiteverify는 siteverify를 한 번도 부르지 않았는지 본다.
func assertNoSiteverify(t *testing.T, sv *siteverify) {
	t.Helper()
	require.Empty(t, sv.calls(), "siteverify 요청")
}
