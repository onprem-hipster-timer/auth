package clientid_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

func TestFetchRefusedAddress(t *testing.T) {
	refused := map[string][]string{
		"사설 IPv4 주소":    {"10.0.0.1"},
		"문서용 IPv6 주소":   {"2001:db8::1"},
		"6to4 릴레이 주소":   {"192.88.99.1"},
		"링크 로컬 IPv6 주소": {"fe80::1"},
		"받지 않는 여러 주소":   {"192.168.0.1", "100.64.0.1", "fc00::1"},
	}
	for name, addrs := range refused {
		t.Run("이름이 "+name+"로 풀리면 프록시에도 연결하지 않고 다시 시도할 수 없는 연결 오류다", func(t *testing.T) {
			s := serve(t, nil)
			p := startProxy(t, nil)
			opts := options(t, s, map[string][]string{docHost: addrs})
			opts.Proxy = p.Addr().String()
			_, err := clientid.New(opts).Fetch(t.Context(), docURL)
			requireFailure(t, err, clientid.ReasonUnreachable, false)
			conns, _ := p.seen()
			assert.Zero(t, conns)
		})
	}
	t.Run("루프백을 허용하지 않으면 127.0.0.1로 풀린 이름의 서버에 연결하지 않는다", func(t *testing.T) {
		s := serve(t, nil)
		opts := options(t, s, nil)
		opts.AllowLoopback = false
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, false)
		requests, conns := s.seen()
		assert.Empty(t, requests)
		assert.Zero(t, conns)
	})
}

func TestFetchMixedAddresses(t *testing.T) {
	mixed := map[string][]string{
		"받지 않는 IPv4 주소가 앞":  {"10.0.0.1", "127.0.0.1"},
		"받지 않는 IPv4 주소가 뒤":  {"127.0.0.1", "10.0.0.1"},
		"받지 않는 IPv6 주소와 함께": {"fe80::1", "127.0.0.1"},
	}
	for name, addrs := range mixed {
		t.Run(name+"인 이름 풀이 결과는 주소마다 확인해 받는 주소로만 프록시에 터널을 연다", func(t *testing.T) {
			s := serve(t, nil)
			p := startProxy(t, nil)
			opts := options(t, s, map[string][]string{docHost: addrs})
			opts.Proxy = p.Addr().String()
			doc, err := clientid.New(opts).Fetch(t.Context(), docURL)
			require.NoError(t, err)
			assert.Equal(t, docBody, string(doc.Body))
			_, conns := s.seen()
			assert.Equal(t, 1, conns)
			_, targets := p.seen()
			assert.Equal(t, []string{target(s, "127.0.0.1")}, targets)
		})
	}
}

func TestFetchConnectionFailures(t *testing.T) {
	t.Run("이름을 풀 수 없으면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		s := serve(t, nil)
		opts := options(t, s, map[string][]string{"other.example.com": {"127.0.0.1"}})
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
	})
	t.Run("이름을 풀 수 없어도 호스트 이름 그대로만 질의하고 다른 이름을 덧붙여 질의하지 않는다", func(t *testing.T) {
		s := serve(t, nil)
		var mu sync.Mutex
		var asked []string
		opts := options(t, s, nil)
		opts.Resolver = recordingResolver(t, map[string][]string{}, func(name string) {
			mu.Lock()
			defer mu.Unlock()
			asked = append(asked, name)
		})
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		mu.Lock()
		defer mu.Unlock()
		require.NotEmpty(t, asked)
		for _, name := range asked {
			assert.Equal(t, docHost+".", name)
		}
	})
	t.Run("프록시가 서버에 연결하지 못하면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		s := serve(t, nil)
		opts := options(t, s, nil)
		s.Close()
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
	})
	t.Run("서버 인증서를 확인할 수 없으면 같은 연결 오류이고 문구에 인증서 오류가 없다", func(t *testing.T) {
		s := serve(t, nil)
		opts := options(t, s, nil)
		opts.RootCAs = nil
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		require.Error(t, errors.Unwrap(err))
		assert.Contains(t, errors.Unwrap(err).Error(), "certificate")
		requests, _ := s.seen()
		assert.Empty(t, requests)
	})
	t.Run("인증서의 이름이 호스트와 다르면 같은 연결 오류다", func(t *testing.T) {
		s := serve(t, nil)
		opts := options(t, s, map[string][]string{"client.example.org": {"127.0.0.1"}})
		_, err := clientid.New(opts).Fetch(t.Context(), "https://client.example.org/oauth/client.json")
		requireFailure(t, err, clientid.ReasonUnreachable, true)
	})
}

func TestFetchIgnoresProxyEnvironment(t *testing.T) {
	t.Run("HTTPS_PROXY와 HTTP_PROXY가 있어도 그 프록시를 거치지 않고 정한 프록시로만 연결한다", func(t *testing.T) {
		var proxied atomic.Int32
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			proxied.Add(1)
			w.WriteHeader(http.StatusBadGateway)
		}))
		t.Cleanup(proxy.Close)
		for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY"} {
			t.Setenv(name, proxy.URL)
		}
		t.Setenv("NO_PROXY", "")
		s := serve(t, nil)
		p := startProxy(t, nil)
		opts := options(t, s, nil)
		opts.Proxy = p.Addr().String()
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		assert.Zero(t, proxied.Load())
		requests, _ := s.seen()
		assert.Len(t, requests, 1)
		_, targets := p.seen()
		assert.Len(t, targets, 1)
	})
}
