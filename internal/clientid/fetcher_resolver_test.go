package clientid_test

import (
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
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// dohHost는 테스트용 DNS over HTTPS 서버의 호스트 이름이다. 테스트용 서버 인증서가 *.example.com을 담는다.
const dohHost = "dns.example.com"

// dohServer는 질의를 names로 답하는 테스트용 DNS over HTTPS 서버다(dnsAnswer). status가 200이 아니면 그 상태로만 답한다.
// 질의받은 이름을 기록한다.
type dohServer struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
}

func (s *dohServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.asked...)
}

func serveDoH(t *testing.T, names map[string][]string, status int) *dohServer {
	t.Helper()
	s := &dohServer{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		answer, err := dnsAnswer(body, names, func(name string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.asked = append(s.asked, name)
		})
		if status != http.StatusOK || err != nil {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(answer)
	}))
	t.Cleanup(s.Close)
	return s
}

// dohOptions는 options에 ResolverURL로 d를 더한 설정이다. Resolver는 dohHost만 127.0.0.1로 풀고 질의받은 이름을 asked에 담는다.
func dohOptions(t *testing.T, s *docServer, d *dohServer, asked *[]string) clientid.Options {
	t.Helper()
	opts := options(t, s, nil)
	var mu sync.Mutex
	opts.Resolver = recordingResolver(t, map[string][]string{dohHost: {"127.0.0.1"}}, func(name string) {
		mu.Lock()
		defer mu.Unlock()
		*asked = append(*asked, name)
	})
	opts.ResolverURL = "https://" + net.JoinHostPort(dohHost, strconv.Itoa(d.Listener.Addr().(*net.TCPAddr).Port)) + "/dns-query"
	return opts
}

func TestFetchWithResolverURL(t *testing.T) {
	t.Run("문서 호스트는 DNS over HTTPS로만 묻고 시스템 이름 풀이에는 그 서버의 호스트 이름만 묻는다", func(t *testing.T) {
		s := serve(t, nil)
		d := serveDoH(t, map[string][]string{docHost: {"127.0.0.1"}}, http.StatusOK)
		var asked []string
		opts := dohOptions(t, s, d, &asked)
		p := startProxy(t, nil)
		opts.Proxy = p.Addr().String()
		doc, err := clientid.New(opts).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		assert.Equal(t, docBody, string(doc.Body))
		assert.ElementsMatch(t, []string{docHost + ".", docHost + "."}, d.seen())
		assert.NotEmpty(t, asked)
		assert.NotContains(t, asked, docHost+".")
		_, targets := p.seen()
		assert.Equal(t, []string{target(s, "127.0.0.1")}, targets)
	})
	t.Run("ResolverURL을 정하지 않으면 CLIENT_ID_METADATA_RESOLVER의 주소로 묻는다", func(t *testing.T) {
		s := serve(t, nil)
		d := serveDoH(t, map[string][]string{docHost: {"127.0.0.1"}}, http.StatusOK)
		var asked []string
		opts := dohOptions(t, s, d, &asked)
		t.Setenv(envvar.ClientIDMetadataResolver.Name, opts.ResolverURL)
		opts.ResolverURL = ""
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		assert.Len(t, d.seen(), 2)
	})
}

func TestFetchWithResolverURLFailures(t *testing.T) {
	cases := []struct {
		name      string
		names     map[string][]string
		status    int
		transient bool
	}{
		{"0.0.0.0과 ::로 답하면 다시 시도할 수 없는", map[string][]string{docHost: {"0.0.0.0", "::"}}, http.StatusOK, false},
		{"NXDOMAIN으로 답하면 다시 시도할 수 있는", map[string][]string{}, http.StatusOK, true},
		{"주소 없이 답하면 다시 시도할 수 있는", map[string][]string{docHost: {}}, http.StatusOK, true},
		{"200이 아닌 상태로 답하면 다시 시도할 수 있는", nil, http.StatusServiceUnavailable, true},
	}
	for _, c := range cases {
		t.Run("DNS over HTTPS 서버가 "+c.name+" 연결 오류이고 프록시에 연결하지 않으며 시스템 이름 풀이로 다시 묻지 않는다", func(t *testing.T) {
			s := serve(t, nil)
			var asked []string
			opts := dohOptions(t, s, serveDoH(t, c.names, c.status), &asked)
			p := startProxy(t, nil)
			opts.Proxy = p.Addr().String()
			_, err := clientid.New(opts).Fetch(t.Context(), docURL)
			requireFailure(t, err, clientid.ReasonUnreachable, c.transient)
			conns, _ := p.seen()
			assert.Zero(t, conns)
			assert.NotContains(t, asked, docHost+".")
		})
	}
}
