// envoyconfig는 Envoy 부트스트랩 설정을 만들어 인자로 받은 파일에 쓴다.
//
//	go run ./cmd/envoyconfig deploy/envoy.json
//
// 0.0.0.0:8080에서 받아 layout.HydraPrefixes로 시작하는 경로와 layout.HydraPaths와 같은 경로는 Hydra로, 그 밖은 Kratos로 넘긴다.
// 모든 요청은 넘기기 전에 ext_proc로 policy 서비스에 묻고, policy 서비스에 닿지 않으면 넘기지 않는다.
package main

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"time"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	endpointv3 "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	routerv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// policy 서비스가 응답 단계에서 courier 잡 실행을 기다리는 시간(최대 10초)보다 길게 둔다
const messageTimeout = 11 * time.Second

func main() {
	if len(os.Args) != 2 {
		log.Fatal("사용법: envoyconfig <출력 파일>")
	}
	out, err := render()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[1], out, 0o644); err != nil {
		log.Fatal(err)
	}
}

// render는 부트스트랩 설정을 들여쓴 JSON으로 만든다
func render() ([]byte, error) {
	out, err := protojson.Marshal(bootstrap())
	if err != nil {
		return nil, err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, out, "", "  "); err != nil {
		return nil, err
	}
	indented.WriteByte('\n')
	return indented.Bytes(), nil
}

func bootstrap() *bootstrapv3.Bootstrap {
	return &bootstrapv3.Bootstrap{
		StaticResources: &bootstrapv3.Bootstrap_StaticResources{
			Listeners: []*listenerv3.Listener{listener()},
			Clusters: []*clusterv3.Cluster{
				cluster("kratos", layout.KratosHost, layout.KratosPort),
				cluster("hydra", layout.HydraHost, layout.HydraPort),
				policyCluster(),
			},
		},
	}
}

func listener() *listenerv3.Listener {
	manager := &hcmv3.HttpConnectionManager{
		StatPrefix:     "ingress",
		NormalizePath:  wrapperspb.Bool(true),
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: routes()},
		HttpFilters: []*hcmv3.HttpFilter{
			{Name: "envoy.filters.http.ext_proc", ConfigType: typed(extProc())},
			{Name: "envoy.filters.http.router", ConfigType: typed(&routerv3.Router{})},
		},
	}
	return &listenerv3.Listener{
		Name:    "ingress",
		Address: socketAddress(layout.ListenHost, layout.ListenPort),
		FilterChains: []*listenerv3.FilterChain{{
			Filters: []*listenerv3.Filter{{
				Name:       "envoy.filters.network.http_connection_manager",
				ConfigType: &listenerv3.Filter_TypedConfig{TypedConfig: mustAny(manager)},
			}},
		}},
	}
}

func routes() *routev3.RouteConfiguration {
	var list []*routev3.Route
	for _, prefix := range layout.HydraPrefixes {
		list = append(list, route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: prefix}}, "hydra"))
	}
	for _, path := range layout.HydraPaths {
		list = append(list, route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Path{Path: path}}, "hydra"))
	}
	list = append(list, route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: "/"}}, "kratos"))
	return &routev3.RouteConfiguration{
		Name: "ingress",
		VirtualHosts: []*routev3.VirtualHost{{
			Name:    "all",
			Domains: []string{"*"},
			Routes:  list,
		}},
	}
}

func route(match *routev3.RouteMatch, cluster string) *routev3.Route {
	return &routev3.Route{
		Match: match,
		Action: &routev3.Route_Route{Route: &routev3.RouteAction{
			ClusterSpecifier: &routev3.RouteAction_Cluster{Cluster: cluster},
		}},
	}
}

// 요청 헤더는 항상 보내고, 나머지 단계는 policy 서비스가 요청 헤더에 답하면서 요청마다 켠다(mode_override)
func extProc() *extprocv3.ExternalProcessor {
	return &extprocv3.ExternalProcessor{
		GrpcService: &corev3.GrpcService{
			TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{ClusterName: "policy"}},
		},
		// policy 서비스에 닿지 않거나 답이 늦으면 요청을 넘기지 않는다
		FailureModeAllow: false,
		ProcessingMode: &extprocv3.ProcessingMode{
			RequestHeaderMode:   extprocv3.ProcessingMode_SEND,
			ResponseHeaderMode:  extprocv3.ProcessingMode_SKIP,
			RequestTrailerMode:  extprocv3.ProcessingMode_SKIP,
			ResponseTrailerMode: extprocv3.ProcessingMode_SKIP,
		},
		AllowModeOverride: true,
		MessageTimeout:    durationpb.New(messageTimeout),
	}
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

// policy 서비스는 gRPC라 HTTP/2로만 붙는다
func policyCluster() *clusterv3.Cluster {
	c := cluster("policy", layout.PolicyHost, layout.PolicyPort)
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

func typed(m proto.Message) *hcmv3.HttpFilter_TypedConfig {
	return &hcmv3.HttpFilter_TypedConfig{TypedConfig: mustAny(m)}
}

func mustAny(m proto.Message) *anypb.Any {
	a, err := anypb.New(m)
	if err != nil {
		log.Fatal(err)
	}
	return a
}
