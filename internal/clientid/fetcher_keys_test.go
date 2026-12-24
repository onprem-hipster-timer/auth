package clientid_test

import (
	"fmt"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

const (
	keysHost = "keys.example.com"
	keysPath = "/jwks.json?tenant=abc"
)

// keysOptions는 docHost와 keysHost를 s로 잇는 설정이다.
func keysOptions(t *testing.T, s *docServer) clientid.Options {
	t.Helper()
	return options(t, s, map[string][]string{docHost: {"127.0.0.1"}, keysHost: {"127.0.0.1"}})
}

func TestFetchKeys(t *testing.T) {
	t.Run("client_id와 호스트가 다른 jwks_uri의 키 집합과 max-age를 문서와 같은 헤더로 요청해 받는다", func(t *testing.T) {
		s := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/jwk-set+json")
			w.Header().Set("Cache-Control", "max-age=300")
			_, _ = w.Write([]byte(`{"keys":[]}`))
		})
		doc, err := clientid.New(keysOptions(t, s)).FetchKeys(t.Context(), docURL, "https://"+keysHost+keysPath)
		require.NoError(t, err)
		assert.Equal(t, `{"keys":[]}`, string(doc.Body))
		assert.Equal(t, int64(300), int64(doc.MaxAge.Seconds()))
		requests, _ := s.seen()
		require.Len(t, requests, 1)
		assert.Equal(t, keysHost, requests[0].Host)
		assert.Equal(t, keysPath, requests[0].URL.RequestURI())
		assert.Equal(t, http.Header{"Accept": {"application/json"}, "User-Agent": {clientid.UserAgent}}, requests[0].Header)
	})
	t.Run("다른 주소로 redirect하는 jwks_uri는 따라가지 않고 상태 오류다", func(t *testing.T) {
		s := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/other.json", http.StatusFound) })
		_, err := clientid.New(keysOptions(t, s)).FetchKeys(t.Context(), docURL, "https://"+keysHost+keysPath)
		requireFailure(t, err, clientid.ReasonStatus, false)
		requests, _ := s.seen()
		assert.Len(t, requests, 1)
	})
	t.Run("받지 않는 IP 주소로 풀리는 jwks_uri에는 연결하지 않는다", func(t *testing.T) {
		s := serve(t, nil)
		opts := options(t, s, map[string][]string{keysHost: {"10.0.0.1"}})
		_, err := clientid.New(opts).FetchKeys(t.Context(), docURL, "https://"+keysHost+keysPath)
		requireFailure(t, err, clientid.ReasonUnreachable, false)
	})
}

func TestFetchKeysPort(t *testing.T) {
	s := serve(t, nil)
	for name, tc := range map[string]struct{ port, want string }{
		"포트를 적은 jwks_uri는 그 포트로": {":8443", "127.0.0.1:8443"}, "포트가 없는 jwks_uri는 443 포트로": {"", "127.0.0.1:443"},
	} {
		t.Run(name+" 연결한다", func(t *testing.T) {
			p := startProxy(t, func(string) string { return "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n" })
			opts := keysOptions(t, s)
			opts.Port, opts.Proxy = 0, p.Addr().String()
			_, err := clientid.New(opts).FetchKeys(t.Context(), docURL, "https://"+keysHost+tc.port+keysPath)
			requireFailure(t, err, clientid.ReasonUnreachable, true)
			_, targets := p.seen()
			assert.Equal(t, []string{tc.want}, targets)
		})
	}
	t.Run("443이 아닌 포트의 jwks_uri에서 키 집합을 받는다", func(t *testing.T) {
		opts := keysOptions(t, s)
		opts.Port = 0
		uri := fmt.Sprintf("https://%s:%d/jwks.json", keysHost, s.Listener.Addr().(*net.TCPAddr).Port)
		_, err := clientid.New(opts).FetchKeys(t.Context(), docURL, uri)
		assert.NoError(t, err)
	})
}

func TestFetchKeysBody(t *testing.T) {
	fetch := func(t *testing.T, size int) (clientid.Document, error) {
		t.Helper()
		s := serve(t, jsonHandler(objectOfSize(size)))
		return clientid.New(keysOptions(t, s)).FetchKeys(t.Context(), docURL, "https://"+keysHost+keysPath)
	}
	t.Run("키 집합의 본문이 32768바이트이면 받는다", func(t *testing.T) {
		doc, err := fetch(t, clientid.MaxKeysBytes)
		require.NoError(t, err)
		assert.Len(t, doc.Body, clientid.MaxKeysBytes)
	})
	t.Run("키 집합의 본문이 32769바이트이면 너무 큰 본문이다", func(t *testing.T) {
		_, err := fetch(t, clientid.MaxKeysBytes+1)
		requireFailure(t, err, clientid.ReasonTooLarge, false)
	})
}

func TestFetchKeysLimit(t *testing.T) {
	t.Run("키 집합은 jwks_uri의 도메인에서 문서와 함께 세고 client_id의 도메인에서는 세지 않는다", func(t *testing.T) {
		hosts := []string{"client.example0.com", "keys.example1.com"}
		_, opts := serveDomains(t, nil, 2, hosts)
		f := clientid.New(opts)
		id, uri := "https://"+hosts[0]+"/c", "https://"+hosts[1]+"/k"
		_, err := f.Fetch(t.Context(), uri)
		require.NoError(t, err)
		for i := range clientid.MaxFetchesPerDomainPerMinute - 1 {
			_, err := f.FetchKeys(t.Context(), id, uri)
			require.NoError(t, err, "%d번째", i+1)
		}
		_, err = f.FetchKeys(t.Context(), id, uri)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		_, err = f.Fetch(t.Context(), id)
		require.NoError(t, err)
	})
	t.Run("모두 합친 상한에 닿은 뒤에도 믿는 클라이언트의 키 집합은 가져오고 다른 클라이언트의 키 집합은 가져오지 않는다", func(t *testing.T) {
		var hosts []string
		for i := range clientid.MaxFetchesPerMinute {
			hosts = append(hosts, limitHost(i))
		}
		hosts = append(hosts, "keys.example9.com")
		_, opts := serveDomains(t, nil, limitDomains+10, hosts)
		f := clientid.New(opts)
		f.Trusted = func(id string) bool { return id == docURL }
		for i := range clientid.MaxFetchesPerMinute {
			_, err := f.FetchKeys(t.Context(), "https://other.example.com/c", "https://"+hosts[i]+"/k")
			require.NoError(t, err, "%d번째", i+1)
		}
		_, err := f.FetchKeys(t.Context(), "https://other.example.com/c", "https://keys.example9.com/k")
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		_, err = f.FetchKeys(t.Context(), docURL, "https://keys.example9.com/k")
		require.NoError(t, err)
	})
}
