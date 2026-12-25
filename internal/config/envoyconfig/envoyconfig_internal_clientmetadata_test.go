package envoyconfig

import (
	"regexp"
	"testing"
	"time"

	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	setfilterstatev3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/set_filter_state/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	http11proxyv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/http_11_proxy/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// findClientMetadataListener는 s로 만든 설정의 클라이언트 정보 리스너다. 없으면 nil이다.
func findClientMetadataListener(s Settings) *listenerv3.Listener {
	for _, l := range bootstrap(s).GetStaticResources().GetListeners() {
		if l.GetName() == "client_metadata" {
			return l
		}
	}
	return nil
}

func TestClientMetadataListener(t *testing.T) {
	on := Settings{ClientIDMetadata: true, ClientMetadataProxy: "10.0.0.7:3128"}
	listener := findClientMetadataListener(on)
	require.NotNil(t, listener)
	var manager hcmv3.HttpConnectionManager
	require.NoError(t, listener.GetFilterChains()[0].GetFilters()[0].GetTypedConfig().UnmarshalTo(&manager))

	t.Run("CLIENT_ID_METADATA_ENABLED를 끄면 클라이언트 정보 리스너와 클라이언트 정보 클러스터가 없다", func(t *testing.T) {
		require.Nil(t, findClientMetadataListener(Settings{}))
		for _, c := range bootstrap(Settings{}).GetStaticResources().GetClusters() {
			require.NotEqual(t, "client_metadata", c.GetName())
		}
	})
	t.Run("클라이언트 정보 리스너는 루프백 주소에서 받고 연결 버퍼 상한이 응답 본문의 상한이다", func(t *testing.T) {
		address := listener.GetAddress().GetSocketAddress()
		require.Equal(t, layout.ClientMetadataListenHost, address.GetAddress())
		require.EqualValues(t, layout.ClientMetadataListenPort, address.GetPortValue())
		require.EqualValues(t, layout.ClientKeysMaxBytes, listener.GetPerConnectionBufferLimitBytes().GetValue())
		require.NotContains(t, filterNames(&manager), httpfilter.BufferName, "요청 본문 상한 필터는 연결 버퍼 상한을 바꾼다")
	})
	t.Run("클라이언트 정보 리스너는 받은 경로를 정규화하지 않는다", func(t *testing.T) {
		require.False(t, manager.GetNormalizePath().GetValue())
		require.False(t, manager.GetMergeSlashes())
		require.Zero(t, manager.GetPathWithEscapedSlashesAction())
	})
	t.Run("문서 요청은 User-Agent로 가르고 포트가 있는 호스트를 받지 않으며 5초까지 기다리고 응답 본문을 모으지 않는다", func(t *testing.T) {
		routes := manager.GetRouteConfig().GetVirtualHosts()[0].GetRoutes()
		require.Len(t, routes, 2)
		document, keys := routes[0], routes[1]
		for r, inverted := range map[*routev3.Route]bool{document: false, keys: true} {
			agent := r.GetMatch().GetHeaders()[1]
			require.Equal(t, "user-agent", agent.GetName())
			require.Equal(t, layout.ClientDocumentUserAgent, agent.GetStringMatch().GetExact())
			require.Equal(t, inverted, agent.GetInvertMatch())
		}
		path := regexp.MustCompile("^(?:" + document.GetMatch().GetSafeRegex().GetRegex() + ")$")
		require.True(t, path.MatchString("/client.example.com/oauth/client.json"))
		require.False(t, path.MatchString("/client.example.com:8443/oauth/client.json"))
		require.Equal(t, 5*time.Second, document.GetRoute().GetTimeout().AsDuration())
		require.Equal(t, 2*time.Second, keys.GetRoute().GetTimeout().AsDuration())
		var body routev3.FilterConfig
		require.NoError(t, document.GetTypedPerFilterConfig()[httpfilter.ClientMetadataBodyName].UnmarshalTo(&body))
		require.True(t, body.GetDisabled())
		require.Contains(t, filterNames(&manager), httpfilter.ClientMetadataBodyName)
		require.NotContains(t, keys.GetTypedPerFilterConfig(), httpfilter.ClientMetadataBodyName)
	})
	t.Run("업스트림 연결은 CLIENT_ID_METADATA_PROXY의 프록시에 요청한 호스트로 가는 CONNECT를 보낸다", func(t *testing.T) {
		var state setfilterstatev3.Config
		for _, f := range manager.GetHttpFilters() {
			if f.GetTypedConfig().MessageIs(&state) {
				require.NoError(t, f.GetTypedConfig().UnmarshalTo(&state))
			}
		}
		require.Len(t, state.GetOnRequestHeaders(), 1)
		require.Equal(t, "%DYNAMIC_METADATA(auth.client_metadata:host)%,10.0.0.7:3128",
			state.GetOnRequestHeaders()[0].GetFormatString().GetTextFormatSource().GetInlineString())
	})
}

func TestClientMetadataKeysLimit(t *testing.T) {
	listener := findClientMetadataListener(Settings{ClientIDMetadata: true, ClientMetadataProxy: "10.0.0.7:3128"})
	require.NotNil(t, listener)
	var manager hcmv3.HttpConnectionManager
	require.NoError(t, listener.GetFilterChains()[0].GetFilters()[0].GetTypedConfig().UnmarshalTo(&manager))
	t.Run("키 요청의 수를 세는 필터는 키 경로에서만 켠다", func(t *testing.T) {
		for _, f := range manager.GetHttpFilters() {
			require.Equal(t, f.GetName() == httpfilter.ClientKeysLimitName, f.GetDisabled(), f.GetName())
		}
		routes := manager.GetRouteConfig().GetVirtualHosts()[0].GetRoutes()
		require.NotContains(t, routes[0].GetTypedPerFilterConfig(), httpfilter.ClientKeysLimitName)
		require.Contains(t, routes[1].GetTypedPerFilterConfig(), httpfilter.ClientKeysLimitName)
	})
}

func TestClientMetadataCluster(t *testing.T) {
	s := Settings{ClientIDMetadata: true, ClientMetadataProxy: "10.0.0.7:3128"}
	for _, c := range bootstrap(s).GetStaticResources().GetClusters() {
		if c.GetName() != "client_metadata" {
			continue
		}
		t.Run("클라이언트 정보 클러스터는 프록시 주소 하나로 가고 상태를 검사하지 않는다", func(t *testing.T) {
			address := c.GetLoadAssignment().GetEndpoints()[0].GetLbEndpoints()[0].GetEndpoint().GetAddress().GetSocketAddress()
			require.Equal(t, "10.0.0.7", address.GetAddress())
			require.EqualValues(t, 3128, address.GetPortValue())
			require.Empty(t, c.GetHealthChecks())
		})
		t.Run("클라이언트 정보 클러스터는 요청 하나마다 연결을 닫고 인증서 이름을 요청한 호스트로 확인한다", func(t *testing.T) {
			var options httpv3.HttpProtocolOptions
			require.NoError(t, c.GetTypedExtensionProtocolOptions()["envoy.extensions.upstreams.http.v3.HttpProtocolOptions"].UnmarshalTo(&options))
			require.EqualValues(t, 1, options.GetCommonHttpProtocolOptions().GetMaxRequestsPerConnection().GetValue())
			require.True(t, options.GetUpstreamHttpProtocolOptions().GetAutoSni())
			require.True(t, options.GetUpstreamHttpProtocolOptions().GetAutoSanValidation())
		})
		t.Run("클라이언트 정보 클러스터는 프록시 터널 위에서 시스템 CA로 인증서를 확인하고 TLS 1.3까지 쓴다", func(t *testing.T) {
			var proxy http11proxyv3.Http11ProxyUpstreamTransport
			require.NoError(t, c.GetTransportSocket().GetTypedConfig().UnmarshalTo(&proxy))
			var tls tlsv3.UpstreamTlsContext
			require.NoError(t, proxy.GetTransportSocket().GetTypedConfig().UnmarshalTo(&tls))
			common := tls.GetCommonTlsContext()
			require.NotEmpty(t, common.GetValidationContext().GetTrustedCa().GetFilename())
			require.Equal(t, tlsv3.TlsParameters_TLSv1_3, common.GetTlsParams().GetTlsMaximumProtocolVersion())
		})
		return
	}
	require.Fail(t, "클라이언트 정보 클러스터가 없음")
}
