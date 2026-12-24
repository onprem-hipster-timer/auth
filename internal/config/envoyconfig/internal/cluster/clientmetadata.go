package cluster

import (
	"net/netip"

	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	http11proxyv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/http_11_proxy/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// proxySocketName은 HTTP CONNECT 프록시를 거쳐 연결하는 전송 소켓의 이름이다.
const proxySocketName = "envoy.transport_sockets.http_11_proxy"

// ClientMetadata는 proxy에 CONNECT 터널을 열고 그 위에서 TLS로 요청의 Host에 연결하는 클러스터다. SNI와 확인하는 인증서 이름은
// 그 호스트이고, 그 밖의 TLS 설정은 URL과 같다. 요청이 끝나면 연결을 닫고, 상태를 검사하지 않아 요청이 없는 동안 연결이 없다.
func ClientMetadata(proxy netip.AddrPort) *clusterv3.Cluster {
	c := Static(ClientMetadataName, proxy.Addr().String(), uint32(proxy.Port()))
	c.ConnectTimeout = durationpb.New(layout.ClientMetadataConnectTimeout)
	c.TransportSocket = transportSocket(proxySocketName, &http11proxyv3.Http11ProxyUpstreamTransport{
		TransportSocket: transportSocket(tlsSocketName, &tlsv3.UpstreamTlsContext{CommonTlsContext: systemTLS()}),
	})
	c.TypedExtensionProtocolOptions = map[string]*anypb.Any{
		"envoy.extensions.upstreams.http.v3.HttpProtocolOptions": typedconfig.Any(&httpv3.HttpProtocolOptions{
			CommonHttpProtocolOptions:   &corev3.HttpProtocolOptions{MaxRequestsPerConnection: wrapperspb.UInt32(1)},
			UpstreamHttpProtocolOptions: &corev3.UpstreamHttpProtocolOptions{AutoSni: true, AutoSanValidation: true},
			UpstreamProtocolOptions: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_{
				ExplicitHttpConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig{
					ProtocolConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_HttpProtocolOptions{
						HttpProtocolOptions: &corev3.Http1ProtocolOptions{},
					},
				},
			},
		}),
	}
	return c
}
