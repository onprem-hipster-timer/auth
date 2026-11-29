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

func ok(http.ResponseWriter, *http.Request) {}

// assertHookKey는 헤더 설정 header로 만든 MailSubmitHook이 요청 하나를 보내고 X-Hook-Key가 want인지 검사한다.
func assertHookKey(t *testing.T, header, want string) {
	t.Helper()
	h, got := hookAt(t, "/mail", header, ok)
	if err := h.Start(t.Context()); err != nil || len(got()) != 1 || got()[0].key != want {
		t.Fatalf("err=%v, 요청 %+v", err, got())
	}
}

func TestMailSubmitHook(t *testing.T) {
	t.Run("URL이 있으면 그 URL로 본문 {}인 JSON POST를 한 번 보내고 헤더를 붙인다", func(t *testing.T) {
		h, got := hookAt(t, "/mail", "X-Hook-Key: k1", ok)
		if err := h.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		want := hookRequest{"POST", "/mail", "application/json", "k1", "{}"}
		if g := got(); len(g) != 1 || g[0] != want {
			t.Fatalf("요청이 다름: %+v", g)
		}
	})
	t.Run("헤더 설정이 없으면 헤더를 붙이지 않는다", func(t *testing.T) {
		assertHookKey(t, "", "")
	})
	t.Run("URL이 비어 있으면 아무 요청도 보내지 않는다", func(t *testing.T) {
		h, got := hookAt(t, "", "X-Hook-Key: k1", ok)
		if err := h.Start(t.Context()); err != nil || len(got()) != 0 {
			t.Fatalf("err=%v, 요청 %d개", err, len(got()))
		}
	})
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

func TestMailSubmitHookHeader(t *testing.T) {
	for _, header := range []string{"X-Hook-Key", ": k1", "  : k1"} {
		t.Run("헤더 설정 "+header+"은 이름이나 콜론이 없어 오류다", func(t *testing.T) {
			if _, err := NewMailSubmitHook("http://127.0.0.1/", header); err == nil {
				t.Fatal("오류가 아님")
			}
		})
	}
	t.Run("헤더 값의 앞뒤 공백은 떼고 보낸다", func(t *testing.T) {
		assertHookKey(t, "  X-Hook-Key :  k 2  ", "k 2")
	})
}
