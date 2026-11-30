package envoyconfig

import (
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	endpointv3 "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func consentCluster() *clusterv3.Cluster {
	c := cluster(consentName, layout.ConsentHost, layout.ConsentPort)
	c.HealthChecks = []*corev3.HealthCheck{httpHealthCheck()}
	return c
}

func kratosCluster() *clusterv3.Cluster {
	c := cluster(kratosName, layout.KratosHost, layout.KratosPort)
	c.ConnectTimeout = durationpb.New(layout.KratosConnectTimeout)
	c.HealthChecks = []*corev3.HealthCheck{httpHealthCheck()}
	return c
}

func hydraCluster() *clusterv3.Cluster {
	c := cluster(hydraName, layout.HydraHost, layout.HydraPort)
	c.HealthChecks = []*corev3.HealthCheck{httpHealthCheck()}
	return c
}

func cluster(name, host string, port uint32) *clusterv3.Cluster {
	return &clusterv3.Cluster{
		Name:                 name,
		ClusterDiscoveryType: &clusterv3.Cluster_Type{Type: clusterv3.Cluster_STATIC},
		LoadAssignment: &endpointv3.ClusterLoadAssignment{
			ClusterName: name,
			Endpoints: []*endpointv3.LocalityLbEndpoints{{
				LbEndpoints: []*endpointv3.LbEndpoint{{
					HostIdentifier: &endpointv3.LbEndpoint_Endpoint{Endpoint: &endpointv3.Endpoint{
						Address: socketAddress(host, port),
					}},
				}},
			}},
		},
	}
}

// policy 서비스는 gRPC라 HTTP/2로만 붙고, gRPC 상태 확인 프로토콜로 검사한다.
func policyCluster() *clusterv3.Cluster {
	c := cluster(policyName, layout.PolicyHost, layout.PolicyPort)
	h := healthCheck()
	h.HealthChecker = &corev3.HealthCheck_GrpcHealthCheck_{GrpcHealthCheck: &corev3.HealthCheck_GrpcHealthCheck{}}
	c.HealthChecks = []*corev3.HealthCheck{h}
	c.TypedExtensionProtocolOptions = map[string]*anypb.Any{
		"envoy.extensions.upstreams.http.v3.HttpProtocolOptions": mustAny(&httpv3.HttpProtocolOptions{
			UpstreamProtocolOptions: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_{
				ExplicitHttpConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig{
					ProtocolConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_Http2ProtocolOptions{
						Http2ProtocolOptions: &corev3.Http2ProtocolOptions{},
					},
				},
			},
		}),
	}
	return c
}

func socketAddress(host string, port uint32) *corev3.Address {
	return &corev3.Address{Address: &corev3.Address_SocketAddress{SocketAddress: &corev3.SocketAddress{
		Address:       host,
		PortSpecifier: &corev3.SocketAddress_PortValue{PortValue: port},
	}}}
}
