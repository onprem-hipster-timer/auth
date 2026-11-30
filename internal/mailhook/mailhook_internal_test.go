package mailhook

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type hookRequest struct {
	method, path, contentType, key, body string
}

// hookAt은 기록용 서버의 path로 보내는 Hook과, 서버가 받은 요청을 돌려주는 함수다.
func hookAt(t *testing.T, path, header string, handler http.HandlerFunc) (*Hook, func() []hookRequest) {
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
	h, err := New(url, header)
	require.NoError(t, err)
	return h, func() []hookRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]hookRequest(nil), got...)
	}
}

func TestHookFailure(t *testing.T) {
	t.Run("2xx가 아닌 응답은 실패다", func(t *testing.T) {
		h, got := hookAt(t, "/mail", "", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
		require.Error(t, h.Start(t.Context()))
		require.Len(t, got(), 1)
	})
	t.Run("리다이렉트는 따라가지 않고 실패다", func(t *testing.T) {
		h, got := hookAt(t, "/mail", "", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/mail" {
				http.Redirect(w, r, "/elsewhere", http.StatusFound)
			}
		})
		require.Error(t, h.Start(t.Context()))
		require.Len(t, got(), 1)
	})
	t.Run("기다리는 시간의 상한은 10초다", func(t *testing.T) {
		h, err := New("http://127.0.0.1/", "")
		require.NoError(t, err)
		require.Equal(t, 10*time.Second, h.timeout)
	})
	t.Run("상한 안에 끝나지 않으면 상한이 지난 뒤 실패한다", func(t *testing.T) {
		h, _ := hookAt(t, "/mail", "", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		h.timeout = 300 * time.Millisecond
		started := time.Now()
		err := h.Start(t.Context())
		elapsed := time.Since(started)
		require.Error(t, err)
		require.GreaterOrEqual(t, elapsed, h.timeout, "걸린 시간")
		require.LessOrEqual(t, elapsed, h.timeout+2*time.Second, "걸린 시간")
	})
}
