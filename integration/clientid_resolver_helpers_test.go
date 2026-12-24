//go:build integration

package integration

import (
	"bytes"
	"crypto/tls"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 테스트 프로세스의 DNS over HTTPS 서버의 포트와, config가 읽는 두 주소의 https:// 뒤(compose.features.override.yaml).
const (
	resolverPort            = 9444
	resolverTarget          = "resolver.example.com:9444/dns-query?profile=a%2Fb"
	newDomainResolverTarget = "resolver.example.com:9444/new-domains"
)

// resolverRequest는 DNS over HTTPS 서버가 받은 요청의 주소(호스트와 경로, 쿼리), HTTP 버전, 연결의 키 교환이다.
type resolverRequest struct {
	target, proto string
	group         tls.CurveID
}

// resolverServer는 받은 요청과 TLS 핸드셰이크에 실패한 연결 수를 적는 DNS over HTTPS 서버다.
type resolverServer struct {
	server   *http.Server
	mu       sync.Mutex
	handler  http.HandlerFunc
	requests []resolverRequest
	failed   int
}

// resolverCertificate는 Envoy가 믿는 CA로 서명한 resolver.example.com의 인증서다.
func resolverCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	cert, err := tls.LoadX509KeyPair("/keys-certs/server.crt", "/keys-certs/server.key")
	require.NoError(t, err)
	return cert
}

// startResolver는 resolverPort에서 cert로 받아 handler로 답하는 서버를 띄운다. 테스트가 끝나면 닫는다.
func startResolver(t *testing.T, cert tls.Certificate, handler http.HandlerFunc) *resolverServer {
	t.Helper()
	s := &resolverServer{handler: handler}
	var lc net.ListenConfig
	lis, err := lc.Listen(t.Context(), "tcp", ":"+strconv.Itoa(resolverPort))
	require.NoError(t, err)
	s.server = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, resolverRequest{target: r.Host + r.RequestURI, proto: r.Proto, group: r.TLS.CurveID})
		answer := s.handler
		s.mu.Unlock()
		answer(w, r)
	})}
	s.server.ErrorLog = log.New(s, "", 0)
	s.server.Protocols = new(http.Protocols)
	s.server.Protocols.SetHTTP1(true)
	s.server.Protocols.SetHTTP2(true)
	s.server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
	go func() { _ = s.server.ServeTLS(lis, "", "") }()
	t.Cleanup(s.close)
	return s
}

func (s *resolverServer) close() { _ = s.server.Close() }

// handle은 이후의 요청에 handler로 답하게 한다.
func (s *resolverServer) handle(handler http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handler = handler
}

// Write는 http.Server의 로그를 받아 TLS 핸드셰이크 실패를 센다.
func (s *resolverServer) Write(line []byte) (int, error) {
	if bytes.Contains(line, []byte("TLS handshake error")) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.failed++
	}
	return len(line), nil
}

// took은 지금까지 받은 요청과 TLS 핸드셰이크에 실패한 연결 수를 돌려주고 비운다.
func (s *resolverServer) took() (requests []resolverRequest, failed int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	requests, failed = s.requests, s.failed
	s.requests, s.failed = nil, 0
	return requests, failed
}

// queryListener는 DNS over HTTPS 리스너의 path에 질의 본문을 POST로 보낸 응답이다. Envoy가 시작하는 동안에는 다시 보낸다.
func queryListener(t *testing.T, path string) reply {
	t.Helper()
	address := "http://" + net.JoinHostPort(layout.DoHListenHost, strconv.Itoa(layout.DoHListenPort)) + path
	var out reply
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, strings.NewReader("query"))
		require.NoError(c, err)
		req.Header.Set("Content-Type", "application/dns-message")
		resp, err := client.Do(req)
		require.NoError(c, err)
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		require.NoError(c, err)
		out = reply{status: resp.StatusCode, header: resp.Header, body: string(body)}
	}, 30*time.Second, 100*time.Millisecond)
	return out
}
