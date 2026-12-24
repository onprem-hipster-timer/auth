package envoyconfig

import (
	"testing"
	"time"

	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	dfpclusterv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/clusters/dynamic_forward_proxy/v3"
	dfpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/dynamic_forward_proxy/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// findDoH는 s로 만든 설정의 DNS over HTTPS 리스너와 클러스터다. 없으면 nil이다.
func findDoH(s Settings) (*listenerv3.Listener, *clusterv3.Cluster) {
	var listener *listenerv3.Listener
	var cluster *clusterv3.Cluster
	for _, l := range bootstrap(s).GetStaticResources().GetListeners() {
		if l.GetName() == "doh" {
			listener = l
		}
	}
	for _, c := range bootstrap(s).GetStaticResources().GetClusters() {
		if c.GetName() == "doh" {
			cluster = c
		}
	}
	return listener, cluster
}

// dohManager는 s로 만든 DNS over HTTPS 리스너의 HTTP 연결 관리자다.
func dohManager(t *testing.T, s Settings) *hcmv3.HttpConnectionManager {
	t.Helper()
	listener, _ := findDoH(s)
	require.NotNil(t, listener)
	var manager hcmv3.HttpConnectionManager
	require.NoError(t, listener.GetFilterChains()[0].GetFilters()[0].GetTypedConfig().UnmarshalTo(&manager))
	return &manager
}

const testProxy = "127.0.0.1:4750"

func TestDoHListenerPresence(t *testing.T) {
	for name, s := range map[string]Settings{
		"두 주소를 모두 설정하지 않으면":              {ClientIDMetadata: true, ClientMetadataProxy: testProxy},
		"CLIENT_ID_METADATA_ENABLED를 끄면": {Resolver: "https://dns.example.net/", NewDomainResolver: "https://dns.example.net/"},
	} {
		t.Run(name+" DNS over HTTPS 리스너와 클러스터가 없다", func(t *testing.T) {
			listener, cluster := findDoH(s)
			require.Nil(t, listener)
			require.Nil(t, cluster)
		})
	}
	for path, s := range map[string]Settings{
		"/resolver":            {ClientIDMetadata: true, ClientMetadataProxy: testProxy, Resolver: "https://dns.example.net/"},
		"/new-domain-resolver": {ClientIDMetadata: true, ClientMetadataProxy: testProxy, NewDomainResolver: "https://dns.example.net/"},
	} {
		t.Run("한 주소만 설정하면 "+path+" 경로만 둔다", func(t *testing.T) {
			routes := dohManager(t, s).GetRouteConfig().GetVirtualHosts()[0].GetRoutes()
			require.Len(t, routes, 1)
			require.Equal(t, path, routes[0].GetMatch().GetPath())
		})
	}
}

func TestDoHListener(t *testing.T) {
	s := Settings{ClientIDMetadata: true, ClientMetadataProxy: testProxy,
		Resolver: "https://dns.example.net:8443/dns%2Fquery?x=1&y=a%2Fb", NewDomainResolver: "https://[2001:db8::1]"}
	manager := dohManager(t, s)
	t.Run("두 경로는 저마다 설정한 주소의 호스트, 포트, 경로, 쿼리로 3초까지 기다려 전달한다", func(t *testing.T) {
		routes := manager.GetRouteConfig().GetVirtualHosts()[0].GetRoutes()
		require.Len(t, routes, 2)
		for i, want := range []struct{ path, host, target string }{
			{layout.DoHResolverPath, "dns.example.net:8443", "/dns%2Fquery?x=1&y=a%2Fb"},
			{layout.DoHNewDomainResolverPath, "[2001:db8::1]", "/"},
		} {
			require.Equal(t, want.path, routes[i].GetMatch().GetPath())
			require.Equal(t, "doh", routes[i].GetRoute().GetCluster())
			require.Equal(t, want.target, routes[i].GetRoute().GetPrefixRewrite())
			require.Equal(t, 3*time.Second, routes[i].GetRoute().GetTimeout().AsDuration())
			require.Nil(t, routes[i].GetRoute().GetInternalRedirectPolicy())
			var host dfpv3.PerRouteConfig
			require.NoError(t, routes[i].GetTypedPerFilterConfig()[httpfilter.DoHHostName].UnmarshalTo(&host))
			require.Equal(t, want.host, host.GetHostRewriteLiteral())
		}
	})
	t.Run("전달하는 요청의 :scheme은 resolver와의 연결이 TLS이면 https다", func(t *testing.T) {
		require.True(t, manager.GetSchemeHeaderTransformation().GetMatchUpstream())
	})
	t.Run("루프백 주소에서 받고 응답 본문을 다 모아 4096바이트까지만 넘기며 Location 헤더를 지운다", func(t *testing.T) {
		listener, _ := findDoH(s)
		address := listener.GetAddress().GetSocketAddress()
		require.Equal(t, "127.0.0.1", address.GetAddress())
		require.EqualValues(t, layout.DoHListenPort, address.GetPortValue())
		require.EqualValues(t, 4096, listener.GetPerConnectionBufferLimitBytes().GetValue())
		require.Contains(t, filterNames(manager), httpfilter.DoHBody().GetName())
		require.NotContains(t, filterNames(manager), httpfilter.BufferName, "요청 본문 상한 필터는 연결 버퍼 상한을 바꾼다")
		require.Equal(t, []string{"location"}, manager.GetRouteConfig().GetVirtualHosts()[0].GetResponseHeadersToRemove())
	})
}

func TestDoHCluster(t *testing.T) {
	s := Settings{ClientIDMetadata: true, ClientMetadataProxy: testProxy, Resolver: "https://dns.example.net/dns-query"}
	_, cluster := findDoH(s)
	require.NotNil(t, cluster)
	var names dfpclusterv3.ClusterConfig
	require.NoError(t, cluster.GetClusterType().GetTypedConfig().UnmarshalTo(&names))
	t.Run("필터와 클러스터는 같은 이름 풀이 설정을 쓰고 IPv4와 IPv6 주소를 모두 푼다", func(t *testing.T) {
		var filter dfpv3.FilterConfig
		for _, f := range dohManager(t, s).GetHttpFilters() {
			if f.GetName() == httpfilter.DoHHostName {
				require.NoError(t, f.GetTypedConfig().UnmarshalTo(&filter))
			}
		}
		require.True(t, proto.Equal(names.GetDnsCacheConfig(), filter.GetDnsCacheConfig()))
		require.Equal(t, clusterv3.Cluster_ALL, names.GetDnsCacheConfig().GetDnsLookupFamily())
	})
	var options httpv3.HttpProtocolOptions
	require.NoError(t, cluster.GetTypedExtensionProtocolOptions()["envoy.extensions.upstreams.http.v3.HttpProtocolOptions"].UnmarshalTo(&options))
	t.Run("질의가 없으면 10초 뒤 연결을 닫고 이름을 다시 풀지 않으며 상태를 검사하지 않는다", func(t *testing.T) {
		require.Equal(t, 10*time.Second, options.GetCommonHttpProtocolOptions().GetIdleTimeout().AsDuration())
		require.Equal(t, 10*time.Second, names.GetDnsCacheConfig().GetHostTtl().AsDuration())
		require.Empty(t, cluster.GetHealthChecks())
		require.Nil(t, options.GetAutoConfig().GetHttp2ProtocolOptions().GetConnectionKeepalive())
	})
	t.Run("인증서 이름을 요청한 호스트로 확인하고 TLS 1.3까지 쓰며 키 교환 그룹은 Envoy 기본값을 따른다", func(t *testing.T) {
		require.True(t, options.GetUpstreamHttpProtocolOptions().GetAutoSni())
		require.True(t, options.GetUpstreamHttpProtocolOptions().GetAutoSanValidation())
		var tls tlsv3.UpstreamTlsContext
		require.NoError(t, cluster.GetTransportSocket().GetTypedConfig().UnmarshalTo(&tls))
		common := tls.GetCommonTlsContext()
		require.NotEmpty(t, common.GetValidationContext().GetTrustedCa().GetFilename())
		require.Equal(t, tlsv3.TlsParameters_TLSv1_3, common.GetTlsParams().GetTlsMaximumProtocolVersion())
		require.Empty(t, common.GetTlsParams().GetEcdhCurves())
	})
	t.Run("연결은 3초까지 기다린다", func(t *testing.T) {
		require.Equal(t, 3*time.Second, cluster.GetConnectTimeout().AsDuration())
	})
}
