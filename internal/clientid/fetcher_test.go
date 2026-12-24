package clientid_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

const (
	docHost = "client.example.com"
	docURL  = "https://" + docHost + "/oauth/client.json"
	docBody = `{"client_id":"` + docURL + `"}`
)

// docServer는 Envoy의 클라이언트 정보 리스너 자리다. 문서 주소의 호스트를 경로의 첫 세그먼트로 받는다. 받은 요청과 새 연결 수를 기록한다.
type docServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	conns    int
}

func (s *docServer) seen() (requests []*http.Request, conns int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.requests...), s.conns
}

// serve는 handler로 답하는 서버다. handler가 nil이면 docBody를 application/json으로 답한다.
func serve(t *testing.T, handler http.HandlerFunc) *docServer {
	t.Helper()
	if handler == nil {
		handler = jsonHandler(docBody)
	}
	s := &docServer{}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.Clone(context.Background()))
		s.mu.Unlock()
		handler(w, r)
	}))
	s.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			s.mu.Lock()
			s.conns++
			s.mu.Unlock()
		}
	}
	s.Start()
	t.Cleanup(s.Close)
	return s
}

func jsonHandler(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}
}

// options는 문서를 s에 요청하는 설정이다.
func options(s *docServer) clientid.Options { return clientid.Options{Listener: s.URL} }

// requireFailure는 err가 reason과 transient의 *clientid.Error인지 확인한다.
func requireFailure(t *testing.T, err error, reason clientid.Reason, transient bool) {
	t.Helper()
	var failure *clientid.Error
	require.ErrorAs(t, err, &failure)
	assert.Equal(t, reason, failure.Reason)
	assert.Equal(t, transient, failure.Transient, "Transient")
	assert.Equal(t, string(reason), err.Error())
}

func TestFetch(t *testing.T) {
	t.Run("client_id 주소가 200 JSON 객체로 답하면 본문과 max-age를 돌려준다", func(t *testing.T) {
		s := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=300")
			jsonHandler(docBody)(w, nil)
		})
		doc, err := clientid.New(options(s)).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		assert.Equal(t, docBody, string(doc.Body))
		assert.Equal(t, int64(300), int64(doc.MaxAge.Seconds()))
	})
	t.Run("요청은 문서 주소의 호스트와 경로를 담은 GET이고 Accept, User-Agent 외의 헤더와 본문이 없다", func(t *testing.T) {
		s := serve(t, nil)
		_, err := clientid.New(options(s)).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		requests, _ := s.seen()
		require.Len(t, requests, 1)
		r := requests[0]
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/"+docHost+"/oauth/client.json", r.URL.RequestURI())
		assert.Equal(t, http.Header{"Accept": {"application/json"}, "User-Agent": {clientid.UserAgent}, "Connection": {"close"}}, r.Header)
		assert.Equal(t, int64(0), r.ContentLength)
		assert.Empty(t, r.TransferEncoding)
	})
	t.Run("서버가 쿠키를 주어도 다음 요청에 쿠키를 보내지 않고 연결을 새로 연다", func(t *testing.T) {
		s := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "1", Path: "/"})
			jsonHandler(docBody)(w, nil)
		})
		fetcher := clientid.New(options(s))
		for range 2 {
			_, err := fetcher.Fetch(t.Context(), docURL)
			require.NoError(t, err)
		}
		requests, conns := s.seen()
		require.Len(t, requests, 2)
		assert.Empty(t, requests[1].Header.Values("Cookie"))
		assert.Equal(t, 2, conns)
	})
}

func TestFetchConnectionFailures(t *testing.T) {
	t.Run("리스너에 연결할 수 없으면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		s := serve(t, nil)
		s.Close()
		_, err := clientid.New(options(s)).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
	})
	t.Run("리스너를 정하지 않으면 Envoy의 클라이언트 정보 리스너 주소로 요청한다", func(t *testing.T) {
		assert.Equal(t, "http://127.0.0.1:8083", clientid.Listener)
	})
}

func TestFetchIgnoresProxyEnvironment(t *testing.T) {
	t.Run("HTTP_PROXY와 HTTPS_PROXY가 있어도 리스너에 직접 요청한다", func(t *testing.T) {
		proxy := serve(t, nil)
		for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY"} {
			t.Setenv(name, proxy.URL)
		}
		t.Setenv("NO_PROXY", "")
		s := serve(t, nil)
		_, err := clientid.New(options(s)).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		requests, _ := s.seen()
		assert.Len(t, requests, 1)
		proxied, _ := proxy.seen()
		assert.Empty(t, proxied)
	})
}

func TestListenerURL(t *testing.T) {
	for uri, want := range map[string]string{
		"": "", docURL: "http://listener/" + docHost + "/oauth/client.json",
		"https://Keys.Example.COM:8443/A/../b%2f?u=https://z/": "http://listener/keys.example.com:8443/A/../b%2f?u=https://z/",
		"https://keys.example.com":                             "http://listener/keys.example.com/",
		"https://keys.example.com?a=/b":                        "http://listener/keys.example.com/?a=/b",
	} {
		t.Run(strconv.Quote(uri)+"을 요청하는 리스너의 주소는 "+strconv.Quote(want)+"다", func(t *testing.T) {
			assert.Equal(t, want, clientid.ListenerURL("http://listener", uri))
		})
	}
}
