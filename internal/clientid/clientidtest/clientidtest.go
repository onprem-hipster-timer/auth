// Package clientidtest는 테스트가 문서 서버를 루프백 주소에 띄워 clientid.Fetcher로 가져오게 한다. Envoy의 클라이언트 정보
// 리스너와 DNS over HTTPS 서버 자리를 테스트 안에 띄운다. 테스트에서만 쓴다.
package clientidtest

import (
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// Listener는 hosts의 문서 요청을 TLS 서버 server로 전달하는 클라이언트 정보 리스너 자리를 띄우고 그 주소를 돌려준다. 다른 호스트의
// 요청에는 리스너가 연결하지 못했을 때처럼 503으로 응답한다. 리스너는 t가 끝나면 멈춘다.
func Listener(t testing.TB, server *httptest.Server, hosts ...string) string {
	t.Helper()
	proxy := &httputil.ReverseProxy{Transport: server.Client().Transport, Rewrite: func(r *httputil.ProxyRequest) {
		host, path, _ := strings.Cut(r.In.URL.Path[1:], "/")
		r.Out.URL.Scheme, r.Out.URL.Host = "https", server.Listener.Addr().String()
		r.Out.URL.Path, r.Out.URL.RawPath = "/"+path, ""
		r.Out.Host = host
	}}
	listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if host, _, _ := strings.Cut(r.URL.Path[1:], "/"); !slices.Contains(hosts, host) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(listener.Close)
	return listener.URL
}

// trustOnce는 TrustTestServers가 테스트 프로세스에서 한 번만 정하게 한다. x509.SetFallbackRoots는 두 번 부를 수 없다.
var trustOnce sync.Once

// TrustTestServers는 이 테스트 프로세스에서 시스템의 루트 인증서를 httptest의 TLS 서버가 모두 함께 쓰는 테스트 인증서로 바꾼다. 테스트
// 프로세스가 끝날 때까지 그대로다.
func TrustTestServers(t testing.TB) {
	t.Helper()
	trustOnce.Do(func() {
		server := httptest.NewTLSServer(http.NotFoundHandler())
		defer server.Close()
		roots := x509.NewCertPool()
		roots.AddCert(server.Certificate())
		// 시스템의 루트 인증서가 있어도 바꾸는 설정이다
		t.Setenv("GODEBUG", "x509usefallbackroots=1")
		x509.SetFallbackRoots(roots)
	})
}

// dnsAnswer는 질의 query에 names로 답하는 DNS 메시지다. 없는 이름에는 NXDOMAIN으로 답한다.
func dnsAnswer(query []byte, names map[string]string) ([]byte, error) {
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
	addr, ok := names[name[:len(name)-1]]
	rcode := dnsmessage.RCodeSuccess
	if !ok {
		rcode = dnsmessage.RCodeNameError
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: header.ID, Response: true, Authoritative: true, RCode: rcode})
	_ = b.StartQuestions()
	_ = b.Question(q)
	_ = b.StartAnswers()
	if ok && q.Type == dnsmessage.TypeA {
		rh := dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 60}
		_ = b.AResource(rh, dnsmessage.AResource{A: netip.MustParseAddr(addr).As4()})
	}
	return b.Finish()
}

// DoH는 names의 이름(끝 점 없음)을 그 IPv4 주소 하나로 답하고 없는 이름에는 NXDOMAIN으로 답하는 DNS over HTTPS 서버를
// 루프백 주소에 띄우고, 그 주소(https://127.0.0.1:<포트>/dns-query)와 지금까지 질의받은 이름을 돌려주는 함수를 돌려준다. 서버
// 인증서는 httptest의 테스트 인증서이고, 이 테스트 프로세스가 믿게 한다(TrustTestServers). status가 200이 아니면
// 질의를 기록한 뒤 그 상태로만 답한다. 서버는 t가 끝나면 멈춘다.
func DoH(t testing.TB, names map[string]string, status int) (endpoint string, asked func() []string) {
	t.Helper()
	TrustTestServers(t)
	var mu sync.Mutex
	var seen []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var p dnsmessage.Parser
		if _, err := p.Start(body); err == nil {
			if q, err := p.Question(); err == nil {
				mu.Lock()
				seen = append(seen, q.Name.String())
				mu.Unlock()
			}
		}
		answer, err := dnsAnswer(body, names)
		if status != http.StatusOK || err != nil {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(answer)
	}))
	t.Cleanup(server.Close)
	return server.URL + "/dns-query", func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}
