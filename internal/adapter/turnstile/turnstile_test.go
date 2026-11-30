package turnstile_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
)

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

func (s *siteverify) set(status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, body
}

type siteverifyRequest struct {
	method, path, contentType string
	form                      url.Values
}

const testSecret = "test-secret"

// newTurnstile은 sv를 siteverify로 쓰는 Client다. 비밀 키는 testSecret이다.
func newTurnstile(t *testing.T, sv *siteverify) *turnstile.Client {
	t.Helper()
	server := httptest.NewServer(sv)
	t.Cleanup(server.Close)
	return turnstile.New(server.URL+"/turnstile/v0/siteverify", testSecret)
}

func TestTurnstileVerify(t *testing.T) {
	t.Run("비밀 키와 토큰을 폼 필드 둘로만 POST하고 success가 true면 통과한다", func(t *testing.T) {
		sv := &siteverify{}
		passed, err := newTurnstile(t, sv).Verify(t.Context(), "token-from-widget")
		calls := sv.calls()
		require.True(t, passed)
		require.NoError(t, err)
		require.Len(t, calls, 1)
		require.Equal(t, "POST", calls[0].method)
		require.Equal(t, "/turnstile/v0/siteverify", calls[0].path)
		require.Equal(t, "application/x-www-form-urlencoded", calls[0].contentType)
		require.Len(t, calls[0].form, 2)
		require.Equal(t, testSecret, calls[0].form.Get("secret"))
		require.Equal(t, "token-from-widget", calls[0].form.Get("response"))
	})
	for _, body := range []string{`{"success":false,"error-codes":["invalid-input-response"]}`, `{"success":true,"success":false}`} {
		t.Run("siteverify가 "+body+"로 답하면 통과하지 못한다", func(t *testing.T) {
			sv := &siteverify{body: body}
			passed, err := newTurnstile(t, sv).Verify(t.Context(), "t")
			require.False(t, passed)
			require.NoError(t, err)
		})
	}
}

func TestTurnstileSpentTokens(t *testing.T) {
	t.Run("통과한 토큰을 다시 보내면 siteverify를 부르지 않고 통과하지 못한다", func(t *testing.T) {
		sv := &siteverify{}
		turnstile := newTurnstile(t, sv)
		first, _ := turnstile.Verify(t.Context(), "once")
		second, err := turnstile.Verify(t.Context(), "once")
		require.True(t, first, "첫 번째")
		require.False(t, second, "두 번째")
		require.NoError(t, err)
		require.Len(t, sv.calls(), 1)
	})
	t.Run("통과하지 못한 토큰은 siteverify가 통과로 바뀌어도 다시 받지 않는다", func(t *testing.T) {
		sv := &siteverify{body: `{"success":false}`}
		turnstile := newTurnstile(t, sv)
		passed, err := turnstile.Verify(t.Context(), "once")
		require.False(t, passed, "첫 번째")
		require.NoError(t, err, "첫 번째")
		sv.set(0, "")
		passed, _ = turnstile.Verify(t.Context(), "once")
		require.False(t, passed)
		require.Len(t, sv.calls(), 1)
	})
	t.Run("확인할 수 없던 토큰은 siteverify가 돌아와도 다시 받지 않는다", func(t *testing.T) {
		sv := &siteverify{status: 500}
		turnstile := newTurnstile(t, sv)
		_, err := turnstile.Verify(t.Context(), "once")
		require.Error(t, err, "첫 번째")
		sv.set(0, "")
		passed, err := turnstile.Verify(t.Context(), "once")
		require.False(t, passed)
		require.NoError(t, err)
		require.Len(t, sv.calls(), 1)
	})
	t.Run("다른 토큰은 저마다 확인한다", func(t *testing.T) {
		sv := &siteverify{}
		turnstile := newTurnstile(t, sv)
		for _, token := range []string{"first", "second"} {
			passed, err := turnstile.Verify(t.Context(), token)
			require.True(t, passed, token)
			require.NoError(t, err, token)
		}
		require.Len(t, sv.calls(), 2)
	})
}

func TestTurnstileSpentTokensConcurrent(t *testing.T) {
	t.Run("같은 토큰으로 동시에 다섯 번 확인하면 한 번만 siteverify를 부르고 한 번만 통과한다", func(t *testing.T) {
		sv := &siteverify{delay: 50 * time.Millisecond}
		turnstile := newTurnstile(t, sv)
		results := make(chan bool, 5)
		for range 5 {
			go func() {
				passed, _ := turnstile.Verify(t.Context(), "same")
				results <- passed
			}()
		}
		passedCount := 0
		for range 5 {
			if <-results {
				passedCount++
			}
		}
		require.Equal(t, 1, passedCount, "통과 횟수")
		require.Len(t, sv.calls(), 1)
	})
}
