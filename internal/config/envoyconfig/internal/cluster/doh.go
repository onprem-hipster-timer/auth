package cluster

import (
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	dfpclusterv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/clusters/dynamic_forward_proxy/v3"
	dfpcachev3 "github.com/envoyproxy/go-control-plane/envoy/extensions/common/dynamic_forward_proxy/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// DoH는 요청의 Host에 TLS로 연결하는 클러스터다. SNI와 확인하는 인증서 이름은 그 호스트이고, 그 밖의 TLS 설정은 URL과 같다. HTTP 버전은
// ALPN으로 정한다(HTTP/2를 먼저 제안한다). 호스트 이름은 요청이 올 때 시스템의 이름 풀이로 풀고(DoHNames), 연결은
// layout.DoHIdleTimeout 동안 요청이 없으면 닫으며, 상태를 검사하지 않아 요청이 없는 동안 통신하지 않는다.
func DoH() *clusterv3.Cluster {
	return &clusterv3.Cluster{
		Name:           DoHName,
		LbPolicy:       clusterv3.Cluster_CLUSTER_PROVIDED,
		ConnectTimeout: durationpb.New(layout.DoHTimeout),
		ClusterDiscoveryType: &clusterv3.Cluster_ClusterType{ClusterType: &clusterv3.Cluster_CustomClusterType{
			Name: "envoy.clusters.dynamic_forward_proxy",
			TypedConfig: typedconfig.Any(&dfpclusterv3.ClusterConfig{
				ClusterImplementationSpecifier: &dfpclusterv3.ClusterConfig_DnsCacheConfig{DnsCacheConfig: DoHNames()},
			}),
		}},
		TransportSocket: transportSocket(tlsSocketName, &tlsv3.UpstreamTlsContext{CommonTlsContext: systemTLS()}),
		TypedExtensionProtocolOptions: httpOptions(&httpv3.HttpProtocolOptions{
			CommonHttpProtocolOptions:   &corev3.HttpProtocolOptions{IdleTimeout: durationpb.New(layout.DoHIdleTimeout)},
			UpstreamHttpProtocolOptions: &corev3.UpstreamHttpProtocolOptions{AutoSni: true, AutoSanValidation: true},
			UpstreamProtocolOptions: &httpv3.HttpProtocolOptions_AutoConfig{
				AutoConfig: &httpv3.HttpProtocolOptions_AutoHttpConfig{},
			},
		}),
	}
}

// DoHNames는 DoH 클러스터와 httpfilter.DoHHost가 함께 쓰는 이름 풀이 설정이다. IPv4, IPv6 주소를 모두 풀어 연결되는 주소를 쓰고,
// layout.DoHIdleTimeout 동안 쓰지 않은 이름은 다시 풀지 않고 버린다. 이름 풀이가 실패했으면 다음 요청이 다시 풀고, 이름이 없다는 답은
// layout.DoHIdleTimeout 동안 쓴다.
func DoHNames() *dfpcachev3.DnsCacheConfig {
	return &dfpcachev3.DnsCacheConfig{
		Name:                       DoHName,
		DnsLookupFamily:            clusterv3.Cluster_ALL,
		DnsQueryTimeout:            durationpb.New(layout.DoHTimeout),
		DnsRefreshRate:             durationpb.New(layout.DoHIdleTimeout),
		HostTtl:                    durationpb.New(layout.DoHIdleTimeout),
		DisableDnsRefreshOnFailure: true,
	}
}
