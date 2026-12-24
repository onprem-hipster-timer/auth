//go:build integration

package integration

import (
	"bufio"
	"crypto/rand"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/smokescreen"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// requireClientRefused는 client_id가 id인 인가 요청이 status의 invalid_client인지 확인하고 걸린 시간을 돌려준다.
func requireClientRefused(t *testing.T, id string, status int) time.Duration {
	t.Helper()
	started := time.Now()
	resp := newBrowser(t).do(t, "GET", newMetadataAuthorization(t, id, metadataCallback).url(), nil, "")
	require.Equal(t, status, resp.status, "응답: %s", resp.body)
	require.Equal(t, clientIDRefused(status), resp.body)
	return time.Since(started)
}

func TestEnvoyWithFeaturesHydraClientIDMetadataDocument(t *testing.T) {
	site := startKeysServer(t)
	proxy := startRealSmokescreen(t)
	startClientIDPolicyWith(t, clientid.Options{})
	_, subject := newNamedMember(t, "회원")

	t.Run("policy 서비스는 Envoy 리스너와 프록시를 거친 연결 하나로 문서를 받고 그 클라이언트는 토큰을 받는다", func(t *testing.T) {
		c := site.document(keysHost, "/client.json", "")
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		a.exchangeAndRefresh(t, codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback))
		conns, requests := site.took()
		require.Equal(t, 1, conns)
		require.Equal(t, []string{keysHost + " GET /client.json"}, requests)
		require.Equal(t, []string{"CONNECT " + keysHost + ".:443"}, proxy.took())
		require.Equal(t, http.Header{"Accept": {"application/json"}, "User-Agent": {clientid.UserAgent}}, site.lastHeader())
	})
	t.Run("호스트가 프록시가 연결하지 않는 주소로만 풀리는 문서 주소의 인가 요청은 503으로 답하고 연결하지 않는다", func(t *testing.T) {
		requireClientRefused(t, "https://"+refusedKeysHost+"/client.json", 503)
		conns, _ := site.took()
		require.Zero(t, conns)
		require.Equal(t, []string{"CONNECT " + refusedKeysHost + ".:443"}, proxy.took())
	})
	t.Run("문서가 5 KiB나 32 KiB를 넘으면 400으로 답한다", func(t *testing.T) {
		for path, size := range map[string]int{"/large.json": clientid.MaxBodyBytes, "/huge.json": 2 * layout.ClientKeysMaxBytes} {
			c := site.document(keysHost, path, `,"padding":"`+strings.Repeat("a", size)+`"`)
			requireClientRefused(t, c.id, 400)
		}
	})
	t.Run("문서가 다른 호스트로 리다이렉트하면 따라가지 않고 400으로 답한다", func(t *testing.T) {
		site.handle("/moved.json", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://"+otherKeysHost+"/client.json", http.StatusFound)
		})
		proxy.took()
		requireClientRefused(t, "https://"+keysHost+"/moved.json", 400)
		require.Equal(t, []string{"CONNECT " + keysHost + ".:443"}, proxy.took())
	})
	t.Run("키의 시간 제한보다 늦게 답하는 문서도 문서의 시간 제한 안이면 받는다", func(t *testing.T) {
		c := site.document(keysHost, "/slow.json", "")
		site.delay("/slow.json", layout.ClientKeysTimeout+time.Second)
		resp := newBrowser(t).do(t, "GET", newMetadataAuthorization(t, c.id, metadataCallback).url(), nil, "")
		require.Equal(t, 302, resp.status, "응답: %s", resp.body)
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataListener(t *testing.T) {
	site := startKeysServer(t)
	startRealSmokescreen(t)
	startClientIDPolicyWith(t, clientid.Options{})
	site.handle("/x", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for name, c := range map[string]struct {
		method, target, agent string
		status                int
	}{
		"포트가 없는 문서 요청은 전달한다":        {"GET", "/" + keysHost + "/x", clientid.UserAgent, 204},
		"포트가 있는 문서 요청은 404로 답한다":    {"GET", "/" + keysHost + ":8443/x", clientid.UserAgent, 404},
		"포트가 있는 키 요청은 전달한다":         {"GET", "/" + keysHost + ":8443/x", "Go-http-client/1.1", 204},
		"GET이 아닌 문서 요청은 404로 답한다":   {"POST", "/" + keysHost + "/x", clientid.UserAgent, 404},
		"경로가 없는 요청은 404로 답한다":       {"GET", "/" + keysHost, clientid.UserAgent, 404},
		"호스트에 대문자가 있는 요청은 404로 답한다": {"GET", "/Keys.example.com/x", clientid.UserAgent, 404},
	} {
		t.Run("클라이언트 정보 리스너는 "+name, func(t *testing.T) {
			site.took()
			req, err := http.NewRequestWithContext(t.Context(), c.method, clientid.Listener+c.target, http.NoBody)
			require.NoError(t, err)
			req.Header.Set("User-Agent", c.agent)
			resp, err := client.Do(req)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			require.Equal(t, c.status, resp.StatusCode)
			conns, _ := site.took()
			require.Equal(t, c.status == 204, conns == 1)
		})
	}
}

func TestEnvoyWithFeaturesHydraClientIDMetadataResolver(t *testing.T) {
	relays, err := net.DefaultResolver.LookupHost(t.Context(), keysHost)
	require.NoError(t, err)
	endpoint, asked := clientidtest.DoH(t, map[string]string{resolverOnlyHost: relays[0], otherKeysHost: "0.0.0.0"}, http.StatusOK)
	t.Setenv(envvar.ClientIDMetadataResolver.Name, endpoint)
	site := startKeysServer(t)
	// clientidtest의 서버는 모두 같은 테스트 인증서를 쓴다
	opts := clientid.Options{RootCAs: clientidtest.Options(t, newMetadataClient(t, resolverOnlyHost).server).RootCAs}
	resolver, err := smokescreen.ListenResolver(t.Context(), opts.RootCAs)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resolver.Close() })
	proxy := startRealSmokescreen(t)
	startClientIDPolicyWith(t, opts)
	_, subject := newNamedMember(t, "회원")

	t.Run("문서와 키의 호스트를 CLIENT_ID_METADATA_RESOLVER에만 묻고 답한 주소에 연결해 토큰을 준다", func(t *testing.T) {
		_, err := net.DefaultResolver.LookupHost(t.Context(), resolverOnlyHost)
		require.Error(t, err, "시스템의 이름 풀이는 이 이름을 모른다")
		key := newSigner(t, rand.Text())
		site.publish(t, "/jwks.json", key, 0)
		c := site.document(resolverOnlyHost, "/client.json", keysField("https://"+resolverOnlyHost+"/jwks.json"))
		resp := c.redeem(t, subject, key)
		require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
		conns, requests := site.took()
		require.Equal(t, 2, conns)
		require.Equal(t, []string{resolverOnlyHost + " GET /client.json", resolverOnlyHost + " GET /jwks.json"}, requests)
		target := "CONNECT " + resolverOnlyHost + ".:443"
		require.Equal(t, []string{target, target}, proxy.took())
		require.NotEmpty(t, asked())
		for _, name := range asked() {
			require.Equal(t, resolverOnlyHost+".", name)
		}
	})
	for name, host := range map[string]string{"이름이 없다고 답하면": keysHost, "0.0.0.0으로 답하면": otherKeysHost} {
		t.Run("CLIENT_ID_METADATA_RESOLVER가 "+name+" 시스템의 이름 풀이가 아는 이름이어도 연결하지 않고 503으로 답한다", func(t *testing.T) {
			require.Less(t, requireClientRefused(t, "https://"+host+"/client.json", 503), layout.ClientMetadataConnectTimeout)
			require.Contains(t, asked(), host+".")
			conns, _ := site.took()
			require.Zero(t, conns)
		})
	}
	t.Run("policy 서비스가 질의를 받지 않으면 시스템의 이름 풀이가 아는 이름이어도 연결하지 않고 503으로 답한다", func(t *testing.T) {
		require.NoError(t, resolver.Close())
		requireClientRefused(t, "https://"+keysHost+"/other.json", 503)
		conns, _ := site.took()
		require.Zero(t, conns)
	})
}

// lastAddr는 p의 마지막 주소다.
func lastAddr(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 0x80 >> (i % 8)
	}
	addr, _ := netip.AddrFromSlice(b)
	return addr
}

func TestEnvoyWithFeaturesHydraClientIDMetadataRefusedRanges(t *testing.T) {
	startRealSmokescreen(t)
	for _, p := range smokescreen.RefusedRanges() {
		addrs := []netip.Addr{p.Addr(), lastAddr(p)}
		if p.Addr().Is4In6() {
			// 이 대역은 IPv4 주소로 확인한다. IPv4 대역의 두 주소를 아래에서 IPv6 표기로도 묻는다
			continue
		}
		if p.Addr().Is4() {
			addrs = append(addrs, netip.AddrFrom16(p.Addr().As16()), netip.AddrFrom16(lastAddr(p).As16()))
		}
		t.Run("실제 Smokescreen은 "+p.String()+"의 첫 주소와 마지막 주소에 연결하지 않고 407로 답한다", func(t *testing.T) {
			for _, addr := range addrs {
				require.Equal(t, http.StatusProxyAuthRequired, connectStatus(t, netip.AddrPortFrom(addr, 443).String()), "%s", addr)
			}
		})
	}
}

// connectStatus는 프록시에 target으로 가는 CONNECT를 보낸 응답의 상태다.
func connectStatus(t *testing.T, target string) int {
	t.Helper()
	var d net.Dialer
	conn, err := d.DialContext(t.Context(), "tcp", envvar.ClientIDMetadataProxy.Default)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	_, err = conn.Write([]byte("CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n\r\n"))
	require.NoError(t, err)
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}
