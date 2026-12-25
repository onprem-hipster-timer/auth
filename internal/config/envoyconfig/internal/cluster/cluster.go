// Package cluster는 Envoy가 요청을 전달하는 대상(클러스터)이다. DoH를 뺀 모든 대상은 주소 하나로 가는 클러스터다.
package cluster

import (
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	endpointv3 "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 클러스터 이름.
const (
	KratosName      = "kratos"
	HydraName       = "hydra"
	PolicyName      = "policy"
	ConsentName     = "consent"
	KratosAdminName = "kratos_admin"
	HydraAdminName  = "hydra_admin"
	HookClientName  = "hook_client"
	SmokescreenName = "smokescreen"
	// ClientMetadataName은 client_id 주소의 문서와 private_key_jwt 클라이언트의 jwks_uri로 가는 클러스터다.
	ClientMetadataName = "client_metadata"
	// DoHName은 DNS over HTTPS 주소로 가는 클러스터다.
	DoHName = "doh"
	// AliveName은 Alive 클러스터와 그 대상인 Envoy 내부 리스너의 이름이다.
	AliveName = "alive"
)

// Consent는 인가 서비스다.
func Consent() *clusterv3.Cluster {
	c := Static(ConsentName, layout.ConsentHost, layout.ConsentPort)
	c.HealthChecks = []*corev3.HealthCheck{httpHealthCheck()}
	return c
}

// Kratos는 Kratos 공개 API다.
func Kratos() *clusterv3.Cluster {
	c := Static(KratosName, layout.KratosHost, layout.KratosPort)
	c.ConnectTimeout = durationpb.New(layout.KratosConnectTimeout)
	c.HealthChecks = []*corev3.HealthCheck{httpHealthCheck()}
	return c
}

// Hydra는 Hydra 공개 API다.
func Hydra() *clusterv3.Cluster {
	c := Static(HydraName, layout.HydraHost, layout.HydraPort)
	c.HealthChecks = []*corev3.HealthCheck{httpHealthCheck()}
	return c
}

// KratosAdmin은 Kratos 관리 API다.
func KratosAdmin() *clusterv3.Cluster {
	c := Static(KratosAdminName, layout.KratosAdminHost, layout.KratosAdminPort)
	c.ConnectTimeout = durationpb.New(layout.KratosConnectTimeout)
	return c
}

// HydraAdmin은 Hydra 관리 API다.
func HydraAdmin() *clusterv3.Cluster {
	return Static(HydraAdminName, layout.HydraAdminHost, layout.HydraAdminPort)
}

// Alive는 layout.AlivePath와 같은 조건으로 답하는 Envoy 내부 리스너다. 포트 없이 같은 Envoy 안에서만 연결한다.
func Alive() *clusterv3.Cluster {
	return single(AliveName, &corev3.Address{Address: &corev3.Address_EnvoyInternalAddress{
		EnvoyInternalAddress: &corev3.EnvoyInternalAddress{
			AddressNameSpecifier: &corev3.EnvoyInternalAddress_ServerListenerName{ServerListenerName: AliveName},
		},
	}})
}

// Static은 host:port 하나로 가는 name 클러스터다.
func Static(name, host string, port uint32) *clusterv3.Cluster {
	return single(name, SocketAddress(host, port))
}

// single은 address 하나로 가는 name 클러스터다.
func single(name string, address *corev3.Address) *clusterv3.Cluster {
	return &clusterv3.Cluster{
		Name:                 name,
		ClusterDiscoveryType: &clusterv3.Cluster_Type{Type: clusterv3.Cluster_STATIC},
		LoadAssignment: &endpointv3.ClusterLoadAssignment{
			ClusterName: name,
			Endpoints: []*endpointv3.LocalityLbEndpoints{{
				LbEndpoints: []*endpointv3.LbEndpoint{{
					HostIdentifier: &endpointv3.LbEndpoint_Endpoint{Endpoint: &endpointv3.Endpoint{
						Address: address,
					}},
				}},
			}},
		},
	}
}

// Policy는 policy 서비스다. gRPC라 HTTP/2로만 붙고, gRPC 상태 확인 프로토콜로 검사한다.
func Policy() *clusterv3.Cluster {
	return grpcService(PolicyName, layout.PolicyHost, layout.PolicyPort)
}

// HookClient는 hook-client다. gRPC라 HTTP/2로만 붙고, gRPC 상태 확인 프로토콜로 검사한다. hook-client는 상태 확인에 Hydra를
// 호출하지 않고 답한다.
func HookClient() *clusterv3.Cluster {
	return grpcService(HookClientName, layout.HookClientHost, layout.HookClientPort)
}

// Smokescreen은 Client ID Metadata Document와 클라이언트의 키를 가져오는 연결이 거치는 Smokescreen이다. Envoy는 이 클러스터로 요청을
// 보내지 않고 연결을 받는지만 검사한다. 문서와 키 요청은 ClientMetadata로 보낸다.
func Smokescreen() *clusterv3.Cluster {
	c := Static(SmokescreenName, layout.ProxyHost, layout.ProxyPort)
	h := healthCheck()
	h.HealthChecker = &corev3.HealthCheck_TcpHealthCheck_{TcpHealthCheck: &corev3.HealthCheck_TcpHealthCheck{}}
	c.HealthChecks = []*corev3.HealthCheck{h}
	return c
}

// grpcService는 host:port의 gRPC 서비스로 가는 name 클러스터다.
func grpcService(name, host string, port uint32) *clusterv3.Cluster {
	c := Static(name, host, port)
	h := healthCheck()
	h.HealthChecker = &corev3.HealthCheck_GrpcHealthCheck_{GrpcHealthCheck: &corev3.HealthCheck_GrpcHealthCheck{}}
	c.HealthChecks = []*corev3.HealthCheck{h}
	c.TypedExtensionProtocolOptions = httpOptions(&httpv3.HttpProtocolOptions{
		UpstreamProtocolOptions: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_{
			ExplicitHttpConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig{
				ProtocolConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_Http2ProtocolOptions{
					Http2ProtocolOptions: &corev3.Http2ProtocolOptions{},
				},
			},
		},
	})
	return c
}

// httpOptions는 클러스터가 요청을 보낼 때 쓰는 HTTP 설정을 options로 정한다.
func httpOptions(options *httpv3.HttpProtocolOptions) map[string]*anypb.Any {
	return map[string]*anypb.Any{"envoy.extensions.upstreams.http.v3.HttpProtocolOptions": typedconfig.Any(options)}
}

// SocketAddress는 host:port 주소다.
func SocketAddress(host string, port uint32) *corev3.Address {
	return &corev3.Address{Address: &corev3.Address_SocketAddress{SocketAddress: &corev3.SocketAddress{
		Address:       host,
		PortSpecifier: &corev3.SocketAddress_PortValue{PortValue: port},
	}}}
}
