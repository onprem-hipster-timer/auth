// envoyconfig는 Envoy 부트스트랩 설정을 만들어 인자로 받은 파일에 쓴다.
//
//	go run ./cmd/envoyconfig deploy/envoy.json
//
// 0.0.0.0:8080에서 받아 layout.IdentityPrefix로 시작하는 경로는 접두사를 뗀 경로로 Kratos에, 그 밖은 경로 그대로 Hydra로 넘긴다.
// 모든 요청은 넘기기 전에 ext_proc로 policy 서비스에 묻고, policy 서비스에 닿지 않으면 넘기지 않는다.
// policy 서비스에는 source.address(X-Forwarded-For가 없으면 클라이언트가 붙은 주소)도 보내고, policy 서비스가 x-envoy-* 헤더도
// 지울 수 있게 한다. router는 x-envoy-* 헤더를 붙이지 않는다.
//
// Kratos로 가는 요청은 Host를 Kratos 주소로 바꾸고, Kratos 응답의 Set-Cookie는 지운다. 연결은 3초, 응답은 15초까지 기다린다.
// 리다이렉트는 따라가지 않고 그대로 돌려준다. Kratos로 가는 요청은 본문을 1 MiB까지 다 받은 뒤에 policy 서비스에 묻고,
// 넘으면 413으로 답한다.
//
// 요청은 시작부터 Kratos·Hydra로 다 넘길 때까지(policy 서비스를 기다리는 시간 포함) 60초 안에 끝나야 하고, 넘으면 408로 답한다.
package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net"
	"os"
	"strconv"
	"time"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	mutationrulesv3 "github.com/envoyproxy/go-control-plane/envoy/config/common/mutation_rules/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	endpointv3 "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	bufferv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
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

// policy 서비스가 한 메시지에 답하기까지 기다리는 가장 긴 시간보다 길게 둔다: 게스트 세션의 설정 제출은 whoami(연결 3초 + 응답 15초)
// 다음에 Turnstile 확인(연결 3초 + 응답 5초)을 한다. 응답 단계의 courier 잡 실행 요청은 최대 10초다
const messageTimeout = 27 * time.Second

// Kratos에 연결하는 시간과 응답을 기다리는 시간
const (
	kratosConnectTimeout  = 3 * time.Second
	kratosResponseTimeout = 15 * time.Second
)

// Kratos로 가는 요청 본문의 상한. policy 서비스가 본문을 모아 받는 Envoy 버퍼 한도(연결마다 1 MiB)와 같다.
// 본문을 policy 서비스에 묻기 전에 다 받아 두므로, policy 서비스가 요청 헤더에 답하기 전에 한도를 넘는 본문이 와도 413으로 끝난다
const kratosMaxRequestBytes = 1 << 20

// 요청을 다 받아 넘기기까지 기다리는 시간: policy 서비스의 한 메시지(messageTimeout)에 본문을 보내는 시간의 여유를 더한다
const requestTimeout = 60 * time.Second

const bufferFilter = "envoy.filters.http.buffer"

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
				kratosCluster(),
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
		RequestTimeout: durationpb.New(requestTimeout),
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: routes()},
		HttpFilters: []*hcmv3.HttpFilter{
			{Name: bufferFilter, ConfigType: typed(&bufferv3.Buffer{MaxRequestBytes: wrapperspb.UInt32(kratosMaxRequestBytes)})},
			{Name: "envoy.filters.http.ext_proc", ConfigType: typed(extProc())},
			{Name: "envoy.filters.http.router", ConfigType: typed(&routerv3.Router{SuppressEnvoyHeaders: true})},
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
	hydra := route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: "/"}}, "hydra")
	// Hydra로 가는 요청은 본문을 모으지 않고 그대로 흘려 넘긴다
	hydra.TypedPerFilterConfig = map[string]*anypb.Any{
		bufferFilter: mustAny(&bufferv3.BufferPerRoute{Override: &bufferv3.BufferPerRoute_Disabled{Disabled: true}}),
	}
	list := []*routev3.Route{kratosRoute(), hydra}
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

func kratosRoute() *routev3.Route {
	r := route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: layout.IdentityPrefix}}, "kratos")
	action := r.GetRoute()
	action.PrefixRewrite = "/"
	action.HostRewriteSpecifier = &routev3.RouteAction_HostRewriteLiteral{
		HostRewriteLiteral: net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort)),
	}
	action.Timeout = durationpb.New(kratosResponseTimeout)
	r.ResponseHeadersToRemove = []string{"set-cookie"}
	return r
}

func kratosCluster() *clusterv3.Cluster {
	c := cluster("kratos", layout.KratosHost, layout.KratosPort)
	c.ConnectTimeout = durationpb.New(kratosConnectTimeout)
	return c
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
		RequestAttributes: []string{"source.address"},
		MutationRules:     &mutationrulesv3.HeaderMutationRules{AllowEnvoy: wrapperspb.Bool(true)},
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
