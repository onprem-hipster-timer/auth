package clientid_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

const (
	docHost = "client.example.com"
	docURL  = "https://" + docHost + "/oauth/client.json"
	docBody = `{"client_id":"` + docURL + `"}`
)

// docServer는 테스트용 TLS 서버다. 받은 요청과 새 연결 수를 기록한다.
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

// serve는 handler로 답하는 TLS 서버다. handler가 nil이면 docBody를 application/json으로 답한다.
func serve(t *testing.T, handler http.HandlerFunc) *docServer {
	t.Helper()
	return serveWith(t, handler, nil)
}

// serveWith는 serve와 같고, config가 있으면 그 TLS 설정을 쓴다.
func serveWith(t *testing.T, handler http.HandlerFunc, config *tls.Config) *docServer {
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
	s.TLS = config
	s.StartTLS()
	t.Cleanup(s.Close)
	return s
}

func jsonHandler(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}
}

// options는 테스트용 프록시를 거쳐 s에 연결하는 테스트용 설정이다. 이름 풀이는 names(없으면 docHost → 127.0.0.1)를 쓴다.
func options(t *testing.T, s *docServer, names map[string][]string) clientid.Options {
	t.Helper()
	if names == nil {
		names = map[string][]string{docHost: {"127.0.0.1"}}
	}
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	return clientid.Options{
		AllowLoopback: true,
		Port:          uint16(s.Listener.Addr().(*net.TCPAddr).Port),
		RootCAs:       roots,
		Resolver:      resolverFor(t, names),
		Proxy:         startProxy(t, nil).Addr().String(),
	}
}

// resolverFor는 names의 이름을 그 주소로 푸는 resolver다. 없는 이름에는 NXDOMAIN으로 답한다.
func resolverFor(t *testing.T, names map[string][]string) *net.Resolver {
	t.Helper()
	return recordingResolver(t, names, func(string) {})
}

// recordingResolver는 resolverFor와 같고, 질의받은 이름마다 asked를 부른다.
func recordingResolver(t *testing.T, names map[string][]string, asked func(name string)) *net.Resolver {
	t.Helper()
	return &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go serveDNS(t, server, names, asked)
		return client, nil
	}}
}

// serveDNS는 conn으로 받는 TCP 형식의 DNS 질의에 names로 답한다.
func serveDNS(t *testing.T, conn net.Conn, names map[string][]string, asked func(name string)) {
	defer func() { _ = conn.Close() }()
	for {
		var size [2]byte
		if _, err := io.ReadFull(conn, size[:]); err != nil {
			return
		}
		query := make([]byte, binary.BigEndian.Uint16(size[:]))
		if _, err := io.ReadFull(conn, query); err != nil {
			return
		}
		answer, err := dnsAnswer(query, names, asked)
		if !assert.NoError(t, err) {
			return
		}
		if _, err := conn.Write(binary.BigEndian.AppendUint16(nil, uint16(len(answer)))); err != nil {
			return
		}
		if _, err := conn.Write(answer); err != nil {
			return
		}
	}
}

func dnsAnswer(query []byte, names map[string][]string, asked func(name string)) ([]byte, error) {
	var p dnsmessage.Parser
	header, err := p.Start(query)
	if err != nil {
		return nil, err
	}
	q, err := p.Question()
	if err != nil {
		return nil, err
	}
	name := q.Name.String()
	asked(name)
	addrs, ok := names[name[:len(name)-1]]
	rcode := dnsmessage.RCodeSuccess
	if !ok {
		rcode = dnsmessage.RCodeNameError
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: header.ID, Response: true, Authoritative: true, RCode: rcode})
	_ = b.StartQuestions()
	_ = b.Question(q)
	_ = b.StartAnswers()
	rh := dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 60}
	for _, a := range addrs {
		addr := netip.MustParseAddr(a)
		switch {
		case addr.Is4() && q.Type == dnsmessage.TypeA:
			_ = b.AResource(rh, dnsmessage.AResource{A: addr.As4()})
		case addr.Is6() && q.Type == dnsmessage.TypeAAAA:
			_ = b.AAAAResource(rh, dnsmessage.AAAAResource{AAAA: addr.As16()})
		}
	}
	return b.Finish()
}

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
		doc, err := clientid.New(options(t, s, nil)).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		assert.Equal(t, docBody, string(doc.Body))
		assert.Equal(t, int64(300), int64(doc.MaxAge.Seconds()))
	})
	t.Run("요청은 client_id 경로로 보내는 GET이고 Accept, User-Agent 외의 헤더와 본문이 없다", func(t *testing.T) {
		s := serve(t, nil)
		_, err := clientid.New(options(t, s, nil)).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		requests, _ := s.seen()
		require.Len(t, requests, 1)
		r := requests[0]
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/oauth/client.json", r.URL.RequestURI())
		assert.Equal(t, docHost, r.Host)
		assert.Equal(t, http.Header{"Accept": {"application/json"}, "User-Agent": {clientid.UserAgent}}, r.Header)
		assert.Equal(t, int64(0), r.ContentLength)
		assert.Empty(t, r.TransferEncoding)
	})
	t.Run("서버가 쿠키를 주어도 다음 요청에 쿠키를 보내지 않고 연결을 새로 연다", func(t *testing.T) {
		s := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "1", Path: "/"})
			jsonHandler(docBody)(w, nil)
		})
		fetcher := clientid.New(options(t, s, nil))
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
