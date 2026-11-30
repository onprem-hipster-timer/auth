package extproctest

import (
	"net/http"
	"slices"
	"sync"
	"time"
)

// fakeWhoami는 토큰마다 정한 상태와 본문으로 /sessions/whoami에 답하는 Kratos 자리의 서버다. X-Session-Token이 없으면 Cookie
// 헤더 값으로 세션을 찾는다.
type fakeWhoami struct {
	mu       sync.Mutex
	sessions map[string]string // 토큰이나 Cookie 헤더 값 → 200 본문
	status   int               // 0이 아니면 이 상태로 답한다
	delay    time.Duration
	requests []*http.Request
}

func (k *fakeWhoami) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.mu.Lock()
	k.requests = append(k.requests, r)
	key := r.Header.Get("X-Session-Token")
	if key == "" {
		key = r.Header.Get("Cookie")
	}
	session, ok := k.sessions[key]
	status, delay := k.status, k.delay
	k.mu.Unlock()
	time.Sleep(delay)
	if status == http.StatusFound {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
		return
	}
	if status != 0 {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(session))
		return
	}
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"id":"session_inactive"}}`))
		return
	}
	_, _ = w.Write([]byte(session))
}

func (k *fakeWhoami) calls() []*http.Request {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.requests)
}
