//go:build integration

package integration

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// recordingProxy는 layout.ProxyHost:ProxyPort에서 받아 실제 Smokescreen으로 그대로 잇고, CONNECT 대상을 적는다.
type recordingProxy struct {
	net.Listener
	mu      sync.Mutex
	targets []string
}

func (p *recordingProxy) took() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	targets := p.targets
	p.targets = nil
	return targets
}

func (p *recordingProxy) relay(conn net.Conn, upstream string) {
	defer func() { _ = conn.Close() }()
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	p.mu.Lock()
	p.targets = append(p.targets, req.Method+" "+req.Host)
	p.mu.Unlock()
	var d net.Dialer
	out, err := d.DialContext(req.Context(), "tcp", upstream)
	if err != nil {
		return
	}
	defer func() { _ = out.Close() }()
	if _, err := io.WriteString(out, "CONNECT "+req.Host+" HTTP/1.1\r\nHost: "+req.Host+"\r\n\r\n"); err != nil {
		return
	}
	go func() {
		_, _ = io.Copy(out, br)
		_ = out.Close()
	}()
	_, _ = io.Copy(conn, out)
}

// deploy/compose.yaml의 Smokescreen 이미지를 실행하는 두 서비스의 포트(compose.features.override.yaml).
const (
	smokescreenPort         = 4751
	smokescreenResolverPort = 4752
)

// startRealSmokescreen은 실제 Smokescreen 앞에 recordingProxy를 두고 테스트가 끝나면 멈춘다. CLIENT_ID_METADATA_RESOLVER를 설정했으면
// smokescreen-resolver로, 아니면 smokescreen으로 잇는다. 도는 동안 startSmokescreen은 자리를 새로 열지 않는다.
func startRealSmokescreen(t *testing.T) *recordingProxy {
	t.Helper()
	port := smokescreenPort
	if envvar.ClientIDMetadataResolver.Value() != "" {
		port = smokescreenResolverPort
	}
	upstream := net.JoinHostPort(layout.ProxyHost, strconv.Itoa(port))
	require.Eventually(t, func() bool {
		var d net.Dialer
		conn, err := d.DialContext(t.Context(), "tcp", upstream)
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	}, 30*time.Second, 100*time.Millisecond, "Smokescreen이 연결을 받지 않음")

	if smokescreenLis != nil {
		stopSmokescreen(t)
	}
	var lc net.ListenConfig
	lis, err := lc.Listen(t.Context(), "tcp", net.JoinHostPort(layout.ProxyHost, strconv.Itoa(layout.ProxyPort)))
	require.NoError(t, err)
	p := &recordingProxy{Listener: lis}
	smokescreenLis = p
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			go p.relay(conn, upstream)
		}
	}()
	t.Cleanup(func() {
		if smokescreenLis != nil {
			stopSmokescreen(t)
		}
	})
	return p
}
