//go:build integration

package integration

import (
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// received는 DNS over HTTPS 서버가 받은 요청 하나의 메서드, 헤더, 본문이다.
type resolverReceived struct {
	method string
	header http.Header
	body   string
}

// recordRequest는 받은 요청을 into에 적고 200으로 답하는 handler다.
func recordRequest(into *resolverReceived, mu *sync.Mutex) http.HandlerFunc {
	return func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		*into = resolverReceived{method: r.Method, header: r.Header.Clone(), body: string(body)}
	}
}

// pseudoHeaders는 resolverPort에서 cert로 HTTP/2 연결 하나를 받아 첫 요청의 의사 헤더(:scheme 등)를 돌려주는 채널이다. 요청에는 200으로
// 답한다. net/http의 서버는 :scheme을 handler에 넘기지 않아 프레임을 직접 읽는다.
func pseudoHeaders(t *testing.T, cert tls.Certificate) <-chan map[string]string {
	t.Helper()
	var lc net.ListenConfig
	plain, err := lc.Listen(t.Context(), "tcp", ":"+strconv.Itoa(resolverPort))
	require.NoError(t, err)
	lis := tls.NewListener(plain, &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}, NextProtos: []string{"h2"}})
	t.Cleanup(func() { _ = lis.Close() })
	out := make(chan map[string]string, 1)
	go func() {
		conn, err := lis.Accept()
		if err != nil {
			return
		}
		// Envoy가 이 연결을 다음 테스트의 요청에 다시 쓰지 않도록 테스트가 끝나면 닫는다
		t.Cleanup(func() { _ = conn.Close() })
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		preface := make([]byte, len(http2.ClientPreface))
		if _, err := io.ReadFull(conn, preface); err != nil {
			return
		}
		framer := http2.NewFramer(conn, conn)
		framer.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
		_ = framer.WriteSettings()
		for {
			frame, err := framer.ReadFrame()
			if err != nil {
				return
			}
			switch f := frame.(type) {
			case *http2.SettingsFrame:
				if !f.IsAck() {
					_ = framer.WriteSettingsAck()
				}
			case *http2.MetaHeadersFrame:
				pseudo := map[string]string{}
				for _, field := range f.PseudoFields() {
					pseudo[field.Name] = field.Value
				}
				out <- pseudo
				var block bytes.Buffer
				_ = hpack.NewEncoder(&block).WriteField(hpack.HeaderField{Name: ":status", Value: "200"})
				_ = framer.WriteHeaders(http2.HeadersFrameParam{StreamID: f.StreamID, BlockFragment: block.Bytes(), EndHeaders: true})
				_ = framer.WriteData(f.StreamID, true, []byte("a"))
			}
		}
	}()
	return out
}

// DNS over HTTPS 리스너가 resolver에 전달하는 요청의 모양. Envoy는 policy 서비스가 떠야 시작한다.
func TestEnvoyWithFeaturesPolicyDoHRequest(t *testing.T) {
	startPolicy(t)
	t.Run("DNS over HTTPS 리스너가 TLS로 연결한 resolver에 전달하는 요청의 :scheme은 https이고 :authority는 resolver의 호스트와 포트다", func(t *testing.T) {
		pseudo := pseudoHeaders(t, resolverCertificate(t))
		require.Equal(t, 200, queryListener(t, layout.DoHResolverPath).status)
		select {
		case got := <-pseudo:
			require.Equal(t, map[string]string{
				":method": "POST", ":scheme": "https", ":authority": "resolver.example.com:9444", ":path": "/dns-query?profile=a%2Fb",
			}, got)
		case <-time.After(10 * time.Second):
			require.Fail(t, "resolver가 요청을 받지 못함")
		}
	})
	t.Run("DNS over HTTPS 리스너는 메서드, 헤더, 본문을 받은 그대로 전달하고 다른 헤더를 붙이지 않는다", func(t *testing.T) {
		var (
			got resolverReceived
			mu  sync.Mutex
		)
		startResolver(t, resolverCertificate(t), recordRequest(&got, &mu))
		require.Equal(t, 200, queryListener(t, layout.DoHResolverPath).status)
		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, http.MethodPost, got.method)
		require.Equal(t, "query", got.body)
		require.Equal(t, http.Header{
			"Accept-Encoding": {"gzip"}, "Content-Length": {"5"}, "Content-Type": {"application/dns-message"}, "User-Agent": {"Go-http-client/1.1"},
		}, got.header)
	})
	t.Run("DNS over HTTPS 리스너는 resolver가 시간 제한까지 답하지 않은 뒤에도 다음 질의를 전달한다", func(t *testing.T) {
		doh := startResolver(t, resolverCertificate(t), func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		require.Equal(t, 504, queryListener(t, layout.DoHResolverPath).status)
		doh.handle(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "a") })
		resp := queryListener(t, layout.DoHResolverPath)
		require.Equal(t, 200, resp.status)
		require.Equal(t, "a", resp.body)
	})
}
