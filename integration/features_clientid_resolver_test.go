//go:build integration

package integration

import (
	"crypto/rand"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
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

func TestEnvoyWithFeaturesHydraClientIDMetadataResolver(t *testing.T) {
	relays, err := net.DefaultResolver.LookupHost(t.Context(), keysHost)
	require.NoError(t, err)
	answer, asked := clientidtest.DoH(map[string]string{resolverOnlyHost: relays[0], otherKeysHost: "0.0.0.0"}, http.StatusOK)
	doh := startResolver(t, resolverCertificate(t), answer)
	t.Setenv(envvar.ClientIDMetadataResolver.Name, "https://"+resolverTarget)
	site := startKeysServer(t)
	resolver, err := smokescreen.ListenResolver(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = resolver.Close() })
	proxy := startRealSmokescreen(t)
	startClientIDPolicyWith(t, clientid.Listener())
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
	t.Run("질의는 Envoy가 확인한 HTTP/2 연결로만 CLIENT_ID_METADATA_RESOLVER의 주소에 도착한다", func(t *testing.T) {
		requests, failed := doh.took()
		require.NotEmpty(t, requests)
		for _, r := range requests {
			require.Equal(t, resolverRequest{target: resolverTarget, proto: "HTTP/2.0", group: tls.X25519MLKEM768}, r)
		}
		require.Zero(t, failed, "인증서를 확인하지 못해 끊은 연결")
	})
	for name, host := range map[string]string{"이름이 없다고 답하면": keysHost, "0.0.0.0으로 답하면": otherKeysHost} {
		t.Run("CLIENT_ID_METADATA_RESOLVER가 "+name+" 시스템의 이름 풀이가 아는 이름이어도 연결하지 않고 503으로 답한다", func(t *testing.T) {
			require.Less(t, requireClientRefused(t, "https://"+host+"/client.json", 503), layout.ClientMetadataConnectTimeout)
			require.Contains(t, asked(), host+".")
			conns, _ := site.took()
			require.Zero(t, conns)
		})
	}
	t.Run("CLIENT_ID_METADATA_RESOLVER에 연결하지 못하면 시스템의 이름 풀이가 아는 이름이어도 연결하지 않고 503으로 답한다", func(t *testing.T) {
		doh.close()
		requireClientRefused(t, "https://"+keysHost+"/unreachable.json", 503)
		conns, _ := site.took()
		require.Zero(t, conns)
	})
	t.Run("policy 서비스가 질의를 받지 않으면 시스템의 이름 풀이가 아는 이름이어도 연결하지 않고 503으로 답한다", func(t *testing.T) {
		require.NoError(t, resolver.Close())
		requireClientRefused(t, "https://"+keysHost+"/other.json", 503)
		conns, _ := site.took()
		require.Zero(t, conns)
	})
}

// policy 서비스의 질의 없이 DNS over HTTPS 리스너에 바로 요청한다. Envoy는 policy 서비스가 떠야 시작한다.
func TestEnvoyWithFeaturesPolicyDoHListener(t *testing.T) {
	startPolicy(t)
	answer := func(size int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, strings.Repeat("a", size)) }
	}
	t.Run("DNS over HTTPS 리스너는 resolver의 인증서를 확인하지 못하면 질의를 보내지 않고 503으로 답한다", func(t *testing.T) {
		other := httptest.NewTLSServer(http.NotFoundHandler())
		defer other.Close()
		doh := startResolver(t, other.TLS.Certificates[0], answer(1))
		require.Equal(t, 503, queryListener(t, layout.DoHResolverPath).status)
		requests, failed := doh.took()
		require.Empty(t, requests)
		require.NotZero(t, failed)
	})
	doh := startResolver(t, resolverCertificate(t), answer(1))
	for name, c := range map[string]struct {
		path    string
		handler http.HandlerFunc
		status  int
		target  string
	}{
		"CLIENT_ID_METADATA_RESOLVER의 경로와 쿼리로 전달한다":        {layout.DoHResolverPath, answer(1), 200, resolverTarget},
		"CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER의 경로로 전달한다": {layout.DoHNewDomainResolverPath, answer(1), 200, newDomainResolverTarget},
		"응답 본문이 4 KiB이면 넘긴다":                               {layout.DoHResolverPath, answer(layout.DoHMaxResponseBytes), 200, resolverTarget},
		"응답 본문이 4 KiB를 넘으면 500으로 답한다":                      {layout.DoHResolverPath, answer(layout.DoHMaxResponseBytes + 1), 500, resolverTarget},
		"resolver의 오류 응답은 그 상태로 넘긴다":                       {layout.DoHResolverPath, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) }, 502, resolverTarget},
		"리다이렉트를 따라가지 않고 Location 없이 넘긴다":                   {layout.DoHResolverPath, http.RedirectHandler("https://"+newDomainResolverTarget, http.StatusTemporaryRedirect).ServeHTTP, 307, resolverTarget},
		"다른 경로의 요청은 전달하지 않고 404로 답한다":                      {"/dns-query", answer(1), 404, ""},
	} {
		t.Run("DNS over HTTPS 리스너는 "+name, func(t *testing.T) {
			doh.handle(c.handler)
			resp := queryListener(t, c.path)
			require.Equal(t, c.status, resp.status, "응답: %s", resp.body)
			require.Empty(t, resp.header.Get("Location"))
			requests, _ := doh.took()
			if c.target == "" {
				require.Empty(t, requests)
				return
			}
			require.Equal(t, []resolverRequest{{target: c.target, proto: "HTTP/2.0", group: tls.X25519MLKEM768}}, requests)
		})
	}
	t.Run("DNS over HTTPS 리스너는 resolver가 답하지 않으면 시간 제한 뒤 504로 답한다", func(t *testing.T) {
		doh.handle(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		started := time.Now()
		require.Equal(t, 504, queryListener(t, layout.DoHResolverPath).status)
		require.InDelta(t, layout.DoHTimeout.Seconds(), time.Since(started).Seconds(), 1)
	})
}
