package policy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type hookRequest struct {
	method, path, contentType, key, body string
}

// hookAt은 기록용 서버의 path로 보내는 MailSubmitHook과, 서버가 받은 요청을 돌려주는 함수다.
func hookAt(t *testing.T, path, header string, handler http.HandlerFunc) (*MailSubmitHook, func() []hookRequest) {
	t.Helper()
	var mu sync.Mutex
	var got []hookRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, hookRequest{r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.Header.Get("X-Hook-Key"), string(body)})
		mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	url := ""
	if path != "" {
		url = server.URL + path
	}
	h, err := NewMailSubmitHook(url, header)
	if err != nil {
		t.Fatal(err)
	}
	return h, func() []hookRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]hookRequest(nil), got...)
	}
}

func TestMailSubmitHookFailure(t *testing.T) {
	t.Run("2xx가 아닌 응답은 실패다", func(t *testing.T) {
		h, got := hookAt(t, "/mail", "", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
		if err := h.Start(t.Context()); err == nil || len(got()) != 1 {
			t.Fatalf("err=%v, 요청 %d개", err, len(got()))
		}
	})
	t.Run("리다이렉트는 따라가지 않고 실패다", func(t *testing.T) {
		h, got := hookAt(t, "/mail", "", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/mail" {
				http.Redirect(w, r, "/elsewhere", http.StatusFound)
			}
		})
		if err := h.Start(t.Context()); err == nil || len(got()) != 1 {
			t.Fatalf("err=%v, 요청 %+v", err, got())
		}
	})
	t.Run("기다리는 시간의 상한은 10초다", func(t *testing.T) {
		h, err := NewMailSubmitHook("http://127.0.0.1/", "")
		if err != nil || h.timeout != 10*time.Second {
			t.Fatalf("err=%v, 상한 %s", err, h.timeout)
		}
	})
	t.Run("상한 안에 끝나지 않으면 상한이 지난 뒤 실패한다", func(t *testing.T) {
		h, _ := hookAt(t, "/mail", "", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		h.timeout = 300 * time.Millisecond
		started := time.Now()
		err := h.Start(t.Context())
		elapsed := time.Since(started)
		if err == nil || elapsed < h.timeout || elapsed > h.timeout+2*time.Second {
			t.Fatalf("err=%v, %s 걸림", err, elapsed)
		}
	})
}
