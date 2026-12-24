//go:build integration

package integration

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/smokescreen"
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

// startRealSmokescreen은 go.mod의 Smokescreen을 config가 쓰는 설정으로 띄우고, 그 앞에 recordingProxy를 둔다. 설정은 포트와
// keys-relay의 주소(allow_ranges)만 바꾼다. 테스트가 끝나면 모두 멈춘다. 도는 동안 startSmokescreen은 자리를 새로 열지 않는다.
func startRealSmokescreen(t *testing.T) *recordingProxy {
	t.Helper()
	const upstreamPort = layout.ProxyPort + 1
	relays, err := net.DefaultResolver.LookupHost(t.Context(), keysHost)
	require.NoError(t, err)
	var config map[string]any
	require.NoError(t, json.Unmarshal(smokescreen.Config(), &config))
	config["port"] = upstreamPort
	config["allow_ranges"] = []string{relays[0] + "/32"}
	out, err := json.Marshal(config)
	require.NoError(t, err)
	dir := t.TempDir()
	file, binary := filepath.Join(dir, "smokescreen.json"), filepath.Join(dir, "smokescreen")
	require.NoError(t, os.WriteFile(file, out, 0o600))
	built, err := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "github.com/stripe/smokescreen").CombinedOutput()
	require.NoError(t, err, "%s", built)
	cmd := exec.CommandContext(t.Context(), binary, "--config-file", file)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Wait() })
	upstream := net.JoinHostPort(layout.ProxyHost, strconv.Itoa(upstreamPort))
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
