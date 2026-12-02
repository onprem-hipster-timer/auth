//go:build integration

package integration

import (
	"bufio"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// rawHookRequest는 훅 리스너에 요청 줄과 헤더를 그대로 써서 보내고 응답 상태를 돌려준다.
func rawHookRequest(t *testing.T, requestLine string, header string) int {
	t.Helper()
	var d net.Dialer
	conn, err := d.DialContext(t.Context(), "tcp", net.JoinHostPort(layout.KratosHookListenHost, strconv.Itoa(layout.KratosHookListenPort)))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	_, err = conn.Write([]byte(requestLine + "\r\n" + header + "Content-Length: 2\r\nConnection: close\r\n\r\n{}"))
	require.NoError(t, err)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

// outsideAddress는 이 네트워크 네임스페이스의 루프백이 아닌 IPv4 주소다.
func outsideAddress(t *testing.T) string {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	require.NoError(t, err)
	for _, a := range addrs {
		if ip, ok := a.(*net.IPNet); ok && !ip.IP.IsLoopback() && ip.IP.To4() != nil {
			return ip.IP.String()
		}
	}
	require.Fail(t, "루프백이 아닌 IPv4 주소가 없음")
	return ""
}

func TestEnvoyWithFeaturesKratosHookListenerForwarding(t *testing.T) {
	startKratosPolicy(t)
	waitForHookToken(t)
	hooks := startHooks(t)

	t.Run("받은 Authorization과 Host는 auth가 발급한 토큰과 KRATOS_HOOK_URL의 호스트로 바꿔 전달한다", func(t *testing.T) {
		status := hookListenerStatus(t, "POST", "/settings/profile", http.Header{
			"Authorization": {"Bearer forged"}, "Content-Type": {"application/json"},
		})
		got := hooks.take()
		require.Equal(t, http.StatusOK, status)
		require.Len(t, got, 1)
		require.Equal(t, "/hooks/settings/profile", got[0].path)
		require.Equal(t, "127.0.0.1:9200", got[0].host)
		require.NotEqual(t, "Bearer forged", got[0].key)
		requireHookToken(t, got[0])
	})

	t.Run("다른 호스트를 가리키는 요청 줄과 Host도 KRATOS_HOOK_URL의 호스트로 전달한다", func(t *testing.T) {
		for _, c := range []struct{ line, header string }{
			{"POST http://other.example:9999/login HTTP/1.1", "Host: other.example:9999\r\n"},
			{"POST /login HTTP/1.1", "Host: other.example\r\n"},
		} {
			status := rawHookRequest(t, c.line, c.header)
			got := hooks.take()
			require.Equal(t, http.StatusOK, status, c.line)
			require.Len(t, got, 1, c.line)
			require.Equal(t, "/hooks/login", got[0].path, c.line)
			require.Equal(t, "127.0.0.1:9200", got[0].host, c.line)
		}
	})

	t.Run("토큰은 요청마다 새로 받지 않고 유효한 동안 같은 토큰을 넣는다", func(t *testing.T) {
		var jtis []string
		for range 3 {
			require.Equal(t, http.StatusOK, hookListenerStatus(t, "POST", "/login", http.Header{"Content-Type": {"application/json"}}))
			got := hooks.take()
			require.Len(t, got, 1)
			jtis = append(jtis, requireHookToken(t, got[0]).Jti)
		}
		require.Equal(t, jtis[0], jtis[1])
		require.Equal(t, jtis[0], jtis[2])
	})
}

func TestEnvoyWithFeaturesKratosHookListenerRefusals(t *testing.T) {
	startKratosPolicy(t)
	waitForHookToken(t)
	hooks := startHooks(t)

	t.Run("훅 경로가 아니거나 POST가 아닌 요청은 애플리케이션에 전달하지 않고 404로 응답한다", func(t *testing.T) {
		for _, c := range []struct{ method, path string }{
			{"GET", "/login"}, {"PUT", "/login"}, {"DELETE", "/settings/profile"}, {"POST", "/"}, {"POST", "/logout"},
			{"POST", "/hooks/login"}, {"POST", "/settings"}, {"POST", "/settings/profile/x"}, {"POST", "/LOGIN"},
			{"POST", "/admin/identities"},
		} {
			require.Equal(t, http.StatusNotFound, hookListenerStatus(t, c.method, c.path, nil), "%s %s", c.method, c.path)
		}
		require.Empty(t, hooks.take(), "애플리케이션이 받은 요청")
	})

	t.Run("공개 포트로 보낸 훅 경로 요청은 애플리케이션에 전달하지 않는다", func(t *testing.T) {
		for _, path := range []string{"/login", "/settings/profile"} {
			resp := send(t, "POST", path, http.Header{"Content-Type": {"application/json"}}, "{}")
			require.NoError(t, resp.err)
			require.NotEqual(t, http.StatusOK, resp.status, "%s 응답 %+v", path, resp)
		}
		require.Empty(t, hooks.take(), "애플리케이션이 받은 요청")
	})

	t.Run("훅 리스너는 루프백 주소에서만 연결을 받는다", func(t *testing.T) {
		ip := outsideAddress(t)
		var d net.Dialer
		d.Timeout = 2 * time.Second
		_, err := d.DialContext(t.Context(), "tcp", net.JoinHostPort(ip, strconv.Itoa(layout.KratosHookListenPort)))
		require.Error(t, err, "%s의 훅 리스너 포트", ip)
		conn, err := d.DialContext(t.Context(), "tcp", net.JoinHostPort(ip, strconv.Itoa(layout.ListenPort)))
		require.NoError(t, err, "%s의 공개 포트", ip)
		_ = conn.Close()
	})
}
