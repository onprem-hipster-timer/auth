package clientid_test

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// connectProxy는 테스트용 HTTP CONNECT 프록시다. 받은 연결 수와 CONNECT 대상을 기록하고, answer가 돌려준 상태 줄이 있으면
// 터널을 열지 않고 그 줄로 답한다.
type connectProxy struct {
	net.Listener
	answer  func(target string) string
	mu      sync.Mutex
	conns   int
	targets []string
}

// startProxy는 answer로 답하는 프록시다. answer가 nil이면 모든 대상에 터널을 연다.
func startProxy(t *testing.T, answer func(target string) string) *connectProxy {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	if answer == nil {
		answer = func(string) string { return "" }
	}
	p := &connectProxy{Listener: lis, answer: answer}
	t.Cleanup(func() { _ = lis.Close() })
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			go p.serve(conn)
		}
	}()
	return p
}

func (p *connectProxy) seen() (conns int, targets []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.conns, append([]string(nil), p.targets...)
}

func (p *connectProxy) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	p.mu.Lock()
	p.conns++
	p.mu.Unlock()
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil || req.Method != http.MethodConnect {
		return
	}
	p.mu.Lock()
	p.targets = append(p.targets, req.Host)
	p.mu.Unlock()
	if status := p.answer(req.Host); status != "" {
		_, _ = io.WriteString(conn, status)
		return
	}
	var d net.Dialer
	upstream, err := d.DialContext(req.Context(), "tcp", req.Host)
	if err != nil {
		_, _ = io.WriteString(conn, "HTTP/1.1 502 Bad gateway\r\nContent-Length: 0\r\n\r\n")
		return
	}
	defer func() { _ = upstream.Close() }()
	_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
	go func() { _, _ = io.Copy(upstream, br) }()
	_, _ = io.Copy(conn, upstream)
}

// target은 s에 연결하는 CONNECT 대상(ip:포트)이다.
func target(s *docServer, ip string) string {
	return netip.AddrPortFrom(netip.MustParseAddr(ip), uint16(s.Listener.Addr().(*net.TCPAddr).Port)).String()
}

func TestFetchThroughProxy(t *testing.T) {
	t.Run("프록시에 이름 풀이로 확인한 IP 주소로 CONNECT하고 그 터널로 문서를 가져온다", func(t *testing.T) {
		s := serve(t, nil)
		p := startProxy(t, nil)
		opts := options(t, s, nil)
		opts.Proxy = p.Addr().String()
		doc, err := clientid.New(opts).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		assert.Equal(t, docBody, string(doc.Body))
		_, targets := p.seen()
		assert.Equal(t, []string{target(s, "127.0.0.1")}, targets)
	})
	t.Run("Proxy를 정하지 않으면 CLIENT_ID_METADATA_PROXY의 프록시를 거친다", func(t *testing.T) {
		s := serve(t, nil)
		p := startProxy(t, nil)
		t.Setenv(envvar.ClientIDMetadataProxy.Name, p.Addr().String())
		opts := options(t, s, nil)
		opts.Proxy = ""
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		_, targets := p.seen()
		assert.Len(t, targets, 1)
	})
	t.Run("이름이 IPv4를 담은 IPv6 주소로 풀리면 그 IPv4 주소로 CONNECT한다", func(t *testing.T) {
		s := serve(t, nil)
		p := startProxy(t, nil)
		opts := options(t, s, map[string][]string{docHost: {"::ffff:127.0.0.1"}})
		opts.Proxy = p.Addr().String()
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		_, targets := p.seen()
		assert.Equal(t, []string{target(s, "127.0.0.1")}, targets)
	})
	t.Run("한 주소로 터널을 열지 못하면 다음 받는 주소로 터널을 연다", func(t *testing.T) {
		s := serve(t, nil)
		p := startProxy(t, nil)
		opts := options(t, s, map[string][]string{docHost: {"127.0.0.2", "127.0.0.1"}})
		opts.Proxy = p.Addr().String()
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		require.NoError(t, err)
		_, targets := p.seen()
		assert.Equal(t, []string{target(s, "127.0.0.2"), target(s, "127.0.0.1")}, targets)
	})
}

func TestFetchProxyFailures(t *testing.T) {
	t.Run("프록시가 407로 답하면 다시 시도할 수 없는 연결 오류이고 서버에는 연결하지 않는다", func(t *testing.T) {
		s := serve(t, nil)
		p := startProxy(t, func(string) string { return "HTTP/1.1 407 Request rejected by proxy\r\nContent-Length: 0\r\n\r\n" })
		opts := options(t, s, nil)
		opts.Proxy = p.Addr().String()
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, false)
		_, conns := s.seen()
		assert.Zero(t, conns)
	})
	for _, status := range []string{"429 Too Many Requests", "502 Bad gateway", "504 Gateway timeout"} {
		t.Run("프록시가 "+status+"로 답하면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
			s := serve(t, nil)
			p := startProxy(t, func(string) string { return "HTTP/1.1 " + status + "\r\nContent-Length: 0\r\n\r\n" })
			opts := options(t, s, nil)
			opts.Proxy = p.Addr().String()
			_, err := clientid.New(opts).Fetch(t.Context(), docURL)
			requireFailure(t, err, clientid.ReasonUnreachable, true)
		})
	}
	t.Run("프록시에 연결할 수 없으면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		s := serve(t, nil)
		p := startProxy(t, nil)
		opts := options(t, s, nil)
		opts.Proxy = p.Addr().String()
		require.NoError(t, p.Close())
		_, err := clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
	})
}

func TestFetchProxyTimeout(t *testing.T) {
	t.Parallel()
	t.Run("프록시가 CONNECT에 3초 안에 답하지 않으면 다시 시도할 수 있는 연결 오류다", func(t *testing.T) {
		s := serve(t, nil)
		var lc net.ListenConfig
		lis, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = lis.Close() })
		go func() {
			conn, err := lis.Accept()
			if err == nil {
				time.Sleep(clientid.ConnectTimeout + time.Second)
				_ = conn.Close()
			}
		}()
		opts := options(t, s, nil)
		opts.Proxy = lis.Addr().String()
		start := time.Now()
		_, err = clientid.New(opts).Fetch(t.Context(), docURL)
		requireFailure(t, err, clientid.ReasonUnreachable, true)
		elapsed := time.Since(start)
		assert.GreaterOrEqual(t, elapsed, clientid.ConnectTimeout)
		assert.Less(t, elapsed, clientid.ConnectTimeout+time.Second, strconv.Itoa(int(elapsed.Milliseconds())))
	})
}
