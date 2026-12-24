// Package clientidtest는 테스트가 문서 서버를 루프백 주소에 띄워 clientid.Fetcher로 가져오게 하는 설정이다. 이름 풀이와
// HTTP CONNECT 프록시를 테스트 안에 띄운다. 테스트에서만 쓴다.
package clientidtest

import (
	"bufio"
	"context"
	"crypto/x509"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// Options는 hosts를 모두 127.0.0.1로 풀고, 테스트 안의 프록시를 거쳐 TLS 서버 server의 포트로 연결하며, server의 인증서를 믿는
// 설정이다. 프록시와 이름 풀이는 t가 끝나면 멈춘다.
func Options(t testing.TB, server *httptest.Server, hosts ...string) clientid.Options {
	t.Helper()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	names := make(map[string]string, len(hosts))
	for _, host := range hosts {
		names[host] = "127.0.0.1"
	}
	return clientid.Options{
		AllowLoopback: true,
		Port:          uint16(server.Listener.Addr().(*net.TCPAddr).Port), //nolint:gosec // TCP 포트는 uint16 범위다
		RootCAs:       roots,
		Resolver:      Resolver(names),
		Proxy:         Proxy(t),
	}
}

// Resolver는 names의 이름(끝 점 없음)을 그 IPv4 주소 하나로 풀고, 없는 이름에는 NXDOMAIN으로 답하는 resolver다.
func Resolver(names map[string]string) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go serveDNS(server, names)
		return client, nil
	}}
}

// serveDNS는 conn으로 받는 TCP 형식의 DNS 질의에 names로 답한다.
func serveDNS(conn net.Conn, names map[string]string) {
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
		answer, err := dnsAnswer(query, names)
		if err != nil {
			return
		}
		_, _ = conn.Write(binary.BigEndian.AppendUint16(nil, uint16(len(answer)))) //nolint:gosec // DNS 메시지는 64 KiB보다 작다
		_, _ = conn.Write(answer)
	}
}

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
// 인증서는 httptest의 테스트 인증서다. status가 200이 아니면 질의를 기록한 뒤 그 상태로만 답한다. 서버는 t가 끝나면 멈춘다.
func DoH(t testing.TB, names map[string]string, status int) (endpoint string, asked func() []string) {
	t.Helper()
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

// Proxy는 모든 대상에 터널을 여는 HTTP CONNECT 프록시를 루프백 주소에 띄우고 그 호스트:포트를 돌려준다.
func Proxy(t testing.TB) string {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			go tunnel(conn)
		}
	}()
	return lis.Addr().String()
}

// tunnel은 conn의 CONNECT 요청 대상으로 터널을 연다.
func tunnel(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil || req.Method != http.MethodConnect {
		return
	}
	var d net.Dialer
	upstream, err := d.DialContext(req.Context(), "tcp", req.Host)
	if err != nil {
		_, _ = io.WriteString(conn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")
		return
	}
	defer func() { _ = upstream.Close() }()
	_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
	go func() { _, _ = io.Copy(upstream, br) }()
	_, _ = io.Copy(conn, upstream)
}
