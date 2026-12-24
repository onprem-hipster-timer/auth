package doh_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
)

const host = "client.example.com"

// reply는 질의 q의 응답 m을 고친다. m은 질의의 ID와 질문을 담은 NOERROR 응답으로 시작한다.
type reply func(q dnsmessage.Question, m *dnsmessage.Message)

// record는 name의 레코드다.
func record(name string, body dnsmessage.ResourceBody) dnsmessage.Resource {
	return dnsmessage.Resource{
		Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(name), Class: dnsmessage.ClassINET, TTL: 60},
		Body:   body,
	}
}

// addressRecords는 addrs 중 qtype에 맞는 주소를 name의 레코드로 담는다.
func addressRecords(name string, qtype dnsmessage.Type, addrs ...string) []dnsmessage.Resource {
	var records []dnsmessage.Resource
	for _, s := range addrs {
		addr := netip.MustParseAddr(s)
		switch {
		case addr.Is4() && qtype == dnsmessage.TypeA:
			records = append(records, record(name, &dnsmessage.AResource{A: addr.As4()}))
		case addr.Is6() && qtype == dnsmessage.TypeAAAA:
			records = append(records, record(name, &dnsmessage.AAAAResource{AAAA: addr.As16()}))
		}
	}
	return records
}

// addresses는 질문의 이름과 타입에 맞는 addrs를 답하는 reply다.
func addresses(addrs ...string) reply {
	return func(q dnsmessage.Question, m *dnsmessage.Message) {
		m.Answers = append(m.Answers, addressRecords(q.Name.String(), q.Type, addrs...)...)
	}
}

// dohServer는 테스트용 DNS over HTTPS 서버다. 받은 요청과 질문을 기록한다.
type dohServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	bodies   [][]byte
	queries  []dnsmessage.Question
}

func (s *dohServer) seen() ([]*http.Request, [][]byte, []dnsmessage.Question) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.requests...), append([][]byte(nil), s.bodies...),
		append([]dnsmessage.Question(nil), s.queries...)
}

// serveHTTP는 요청을 기록하고 handler로 답하는 DNS over HTTPS 서버다.
func serveHTTP(t *testing.T, handler func(w http.ResponseWriter, h dnsmessage.Header, q dnsmessage.Question)) *dohServer {
	t.Helper()
	clientidtest.TrustTestServers(t)
	s := &dohServer{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		var p dnsmessage.Parser
		h, err := p.Start(body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		q, _ := p.Question()
		s.mu.Lock()
		s.requests = append(s.requests, req.Clone(t.Context()))
		s.bodies = append(s.bodies, body)
		s.queries = append(s.queries, q)
		s.mu.Unlock()
		handler(w, h, q)
	}))
	t.Cleanup(s.Close)
	return s
}

// serveDNS는 질의를 r로 고친 응답으로 답하는 DNS over HTTPS 서버다.
func serveDNS(t *testing.T, r reply) *dohServer {
	t.Helper()
	return serveHTTP(t, func(w http.ResponseWriter, h dnsmessage.Header, q dnsmessage.Question) {
		m := dnsmessage.Message{
			Header:    dnsmessage.Header{ID: h.ID, Response: true, RecursionDesired: h.RecursionDesired, RecursionAvailable: true},
			Questions: []dnsmessage.Question{q},
		}
		r(q, &m)
		msg, err := m.Pack()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", doh.MediaType)
		_, _ = w.Write(msg)
	})
}

// client는 s에 묻는 Client다.
func client(s *httptest.Server) *doh.Client {
	return doh.New(s.URL+"/dns-query", time.Second)
}

// lookup은 s에 host를 묻는다.
func lookup(t *testing.T, s *httptest.Server) ([]netip.Addr, error) {
	t.Helper()
	return client(s).LookupNetIP(t.Context(), host)
}

// requireFailed는 err가 주소가 없다는 답이 아닌 실패인지 확인한다.
func requireFailed(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	require.NotErrorIs(t, err, doh.ErrNoAddress)
}
