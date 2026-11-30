package policy

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"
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

// clock은 테스트가 옮기는 시계다.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// newTurnstile은 sv를 siteverify로 쓰는 Turnstile이다.
func newTurnstile(t *testing.T, sv *siteverify, secret string) *Turnstile {
	t.Helper()
	server := httptest.NewServer(sv)
	t.Cleanup(server.Close)
	return NewTurnstile(server.URL+"/turnstile/v0/siteverify", secret)
}

func TestTurnstileVerify(t *testing.T) {
	t.Run("비밀 키와 토큰을 폼 필드 둘로만 POST하고 success가 true면 통과한다", func(t *testing.T) {
		sv := &siteverify{}
		passed, err := newTurnstile(t, sv, testSecret).verify(t.Context(), "token-from-widget")
		calls := sv.calls()
		if !passed || err != nil || len(calls) != 1 || calls[0].method != "POST" || calls[0].path != "/turnstile/v0/siteverify" ||
			calls[0].contentType != "application/x-www-form-urlencoded" || len(calls[0].form) != 2 ||
			calls[0].form.Get("secret") != testSecret || calls[0].form.Get("response") != "token-from-widget" {
			t.Fatalf("통과 %v, 오류 %v, 요청 %+v", passed, err, calls)
		}
	})
	for _, body := range []string{`{"success":false,"error-codes":["invalid-input-response"]}`, `{"success":true,"success":false}`} {
		t.Run("siteverify가 "+body+"로 답하면 통과하지 못한다", func(t *testing.T) {
			sv := &siteverify{body: body}
			if passed, err := newTurnstile(t, sv, testSecret).verify(t.Context(), "t"); passed || err != nil {
				t.Fatalf("통과 %v, 오류 %v", passed, err)
			}
		})
	}
}

func TestTurnstileVerifyUnavailable(t *testing.T) {
	unavailable := []struct {
		name   string
		status int
		body   string
	}{
		{"500 응답", 500, `{"success":true}`},
		{"302 리다이렉트", http.StatusFound, ""},
		{"201 응답", 201, `{"success":true}`},
		{"JSON이 아닌 본문", 0, "<html>"},
		{"success가 없는 객체", 0, `{"error-codes":[]}`},
		{"문자열 success", 0, `{"success":"true"}`},
		{"null success", 0, `{"success":null}`},
		{"수 success", 0, `{"success":1}`},
		{"대문자 키 Success", 0, `{"Success":true}`},
		{"JSON 배열", 0, `[{"success":true}]`},
		{"뒤에 값이 더 붙은 JSON", 0, `{"success":true} {}`},
	}
	for _, u := range unavailable {
		t.Run("siteverify가 "+u.name+"으로 답하면 확인할 수 없다", func(t *testing.T) {
			sv := &siteverify{status: u.status, body: u.body}
			passed, err := newTurnstile(t, sv, testSecret).verify(t.Context(), "t")
			if passed || !errors.Is(err, errTurnstileUnavailable) || len(sv.calls()) != 1 {
				t.Fatalf("통과 %v, 오류 %v, 요청 %d번", passed, err, len(sv.calls()))
			}
		})
	}
	t.Run("siteverify에 닿지 않으면 확인할 수 없다", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		if passed, err := NewTurnstile(server.URL, testSecret).verify(t.Context(), "t"); passed || !errors.Is(err, errTurnstileUnavailable) {
			t.Fatalf("통과 %v, 오류 %v", passed, err)
		}
	})
	t.Run("siteverify가 기다리는 시간 상한 안에 답하지 않으면 확인할 수 없다", func(t *testing.T) {
		sv := &siteverify{delay: 500 * time.Millisecond}
		turnstile := newTurnstile(t, sv, testSecret)
		turnstile.client.Timeout = 100 * time.Millisecond
		if passed, err := turnstile.verify(t.Context(), "t"); passed || !errors.Is(err, errTurnstileUnavailable) {
			t.Fatalf("통과 %v, 오류 %v", passed, err)
		}
	})
	t.Run("siteverify는 연결 3초·응답 헤더 5초, 합쳐 8초까지 기다리고 리다이렉트를 따라가지 않는다", func(t *testing.T) {
		turnstile := NewTurnstile("http://127.0.0.1:1/siteverify", testSecret)
		transport := turnstile.client.Transport.(*http.Transport)
		if turnstile.client.Timeout != 8*time.Second || transport.ResponseHeaderTimeout != 5*time.Second || turnstile.client.CheckRedirect == nil {
			t.Fatalf("상한: %s, %s", turnstile.client.Timeout, transport.ResponseHeaderTimeout)
		}
	})
}

func TestTurnstileSpentTokens(t *testing.T) {
	t.Run("통과한 토큰을 다시 보내면 siteverify를 부르지 않고 통과하지 못한다", func(t *testing.T) {
		sv := &siteverify{}
		turnstile := newTurnstile(t, sv, testSecret)
		first, _ := turnstile.verify(t.Context(), "once")
		second, err := turnstile.verify(t.Context(), "once")
		if !first || second || err != nil || len(sv.calls()) != 1 {
			t.Fatalf("첫 번째 %v, 두 번째 %v, 오류 %v, 요청 %d번", first, second, err, len(sv.calls()))
		}
	})
	t.Run("통과하지 못한 토큰은 siteverify가 통과로 바뀌어도 다시 받지 않는다", func(t *testing.T) {
		sv := &siteverify{body: `{"success":false}`}
		turnstile := newTurnstile(t, sv, testSecret)
		if passed, err := turnstile.verify(t.Context(), "once"); passed || err != nil {
			t.Fatalf("첫 번째: 통과 %v, 오류 %v", passed, err)
		}
		sv.set(0, "")
		if passed, _ := turnstile.verify(t.Context(), "once"); passed || len(sv.calls()) != 1 {
			t.Fatalf("통과 %v, 요청 %d번", passed, len(sv.calls()))
		}
	})
	t.Run("확인할 수 없던 토큰은 siteverify가 돌아와도 다시 받지 않는다", func(t *testing.T) {
		sv := &siteverify{status: 500}
		turnstile := newTurnstile(t, sv, testSecret)
		if _, err := turnstile.verify(t.Context(), "once"); err == nil {
			t.Fatal("첫 번째: 오류 없음")
		}
		sv.set(0, "")
		if passed, err := turnstile.verify(t.Context(), "once"); passed || err != nil || len(sv.calls()) != 1 {
			t.Fatalf("통과 %v, 오류 %v, 요청 %d번", passed, err, len(sv.calls()))
		}
	})
	t.Run("다른 토큰은 저마다 확인한다", func(t *testing.T) {
		sv := &siteverify{}
		turnstile := newTurnstile(t, sv, testSecret)
		for _, token := range []string{"first", "second"} {
			if passed, err := turnstile.verify(t.Context(), token); !passed || err != nil {
				t.Fatalf("%s: 통과 %v, 오류 %v", token, passed, err)
			}
		}
		if len(sv.calls()) != 2 {
			t.Fatalf("요청 %d번", len(sv.calls()))
		}
	})
}

func TestTurnstileSpentTokensConcurrent(t *testing.T) {
	t.Run("같은 토큰으로 동시에 다섯 번 확인하면 한 번만 siteverify를 부르고 한 번만 통과한다", func(t *testing.T) {
		sv := &siteverify{delay: 50 * time.Millisecond}
		turnstile := newTurnstile(t, sv, testSecret)
		results := make(chan bool, 5)
		for range 5 {
			go func() {
				passed, _ := turnstile.verify(t.Context(), "same")
				results <- passed
			}()
		}
		passedCount := 0
		for range 5 {
			if <-results {
				passedCount++
			}
		}
		if passedCount != 1 || len(sv.calls()) != 1 {
			t.Fatalf("통과 %d번, 요청 %d번", passedCount, len(sv.calls()))
		}
	})
}

func TestTurnstileTestingSecretKeys(t *testing.T) {
	for secret := range testingSecretKeys {
		t.Run("테스트용 비밀 키 "+secret+"로는 같은 토큰을 두 번 모두 siteverify로 확인한다", func(t *testing.T) {
			sv := &siteverify{}
			turnstile := newTurnstile(t, sv, secret)
			first, _ := turnstile.verify(t.Context(), "XXXX.DUMMY.TOKEN.XXXX")
			second, _ := turnstile.verify(t.Context(), "XXXX.DUMMY.TOKEN.XXXX")
			if !first || !second || len(sv.calls()) != 2 {
				t.Fatalf("첫 번째 %v, 두 번째 %v, 요청 %d번", first, second, len(sv.calls()))
			}
		})
	}
}

func TestTurnstileSpentTokenRecord(t *testing.T) {
	t.Run("받은 토큰은 330초 동안 기억하고 그 뒤에는 잊는다", func(t *testing.T) {
		turnstile := NewTurnstile("", testSecret)
		c := &clock{t: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
		turnstile.now = c.now
		start := c.t
		if !turnstile.claim("a") {
			t.Fatal("처음 보는 토큰을 받지 않음")
		}
		for _, after := range []time.Duration{300 * time.Second, SpentTokenTTL - time.Millisecond} {
			c.t = start.Add(after)
			if turnstile.claim("a") {
				t.Fatalf("%s 뒤에 다시 받음", after)
			}
		}
		c.t = start.Add(SpentTokenTTL)
		if !turnstile.claim("a") {
			t.Fatal("330초 뒤에 받지 않음")
		}
	})
	t.Run("기록이 50,000개로 차면 가장 오래된 토큰부터 잊는다", func(t *testing.T) {
		turnstile := NewTurnstile("", testSecret)
		for i := range SpentTokenMax + 1 {
			turnstile.claim("t" + strconv.Itoa(i))
		}
		if len(turnstile.spent) != SpentTokenMax || turnstile.claim("t1") || turnstile.claim("t"+strconv.Itoa(SpentTokenMax)) {
			t.Fatalf("기록 %d개", len(turnstile.spent))
		}
		if !turnstile.claim("t0") {
			t.Fatal("가장 오래된 토큰을 잊지 않음")
		}
	})
}
