package mailhook_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/mailhook"
)

type hookRequest struct {
	method, path, contentType, key, body string
}

// hookAt은 기록용 서버의 path로 보내는 Hook과, 서버가 받은 요청을 돌려주는 함수다.
func hookAt(t *testing.T, path, header string, handler http.HandlerFunc) (*mailhook.Hook, func() []hookRequest) {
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
	h, err := mailhook.New(url, header)
	require.NoError(t, err)
	return h, func() []hookRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]hookRequest(nil), got...)
	}
}

func ok(http.ResponseWriter, *http.Request) {}

// assertHookKey는 헤더 설정 header로 만든 Hook이 요청 하나를 보내고 X-Hook-Key가 want인지 검사한다.
func assertHookKey(t *testing.T, header, want string) {
	t.Helper()
	h, got := hookAt(t, "/mail", header, ok)
	require.NoError(t, h.Start(t.Context()))
	g := got()
	require.Len(t, g, 1)
	require.Equal(t, want, g[0].key)
}

func TestHook(t *testing.T) {
	t.Run("URL이 있으면 그 URL로 본문 {}인 JSON POST를 한 번 보내고 헤더를 붙인다", func(t *testing.T) {
		h, got := hookAt(t, "/mail", "X-Hook-Key: k1", ok)
		require.NoError(t, h.Start(t.Context()))
		want := hookRequest{"POST", "/mail", "application/json", "k1", "{}"}
		g := got()
		require.Len(t, g, 1)
		require.Equal(t, want, g[0])
	})
	t.Run("헤더 설정이 없으면 헤더를 붙이지 않는다", func(t *testing.T) {
		assertHookKey(t, "", "")
	})
	t.Run("URL이 비어 있으면 아무 요청도 보내지 않는다", func(t *testing.T) {
		h, got := hookAt(t, "", "X-Hook-Key: k1", ok)
		require.NoError(t, h.Start(t.Context()))
		require.Empty(t, got())
	})
}

func TestHookHeader(t *testing.T) {
	for _, header := range []string{"X-Hook-Key", ": k1", "  : k1"} {
		t.Run("헤더 설정 "+header+"은 이름이나 콜론이 없어 오류다", func(t *testing.T) {
			_, err := mailhook.New("http://127.0.0.1/", header)
			require.Error(t, err)
		})
	}
	t.Run("헤더 값의 앞뒤 공백은 떼고 보낸다", func(t *testing.T) {
		assertHookKey(t, "  X-Hook-Key :  k 2  ", "k 2")
	})
}
