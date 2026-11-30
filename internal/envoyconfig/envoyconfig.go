// Package envoyconfig는 Envoy 부트스트랩 설정을 만든다. cmd/envoyconfig는 기본 설정(Settings{})을 deploy/envoy.json에 쓰고,
// policy 이미지(cmd/policy config)는 시작할 때 환경 변수로 읽은 Settings로 만든 설정을 Envoy와 공유하는 볼륨에 쓴다.
//
// 0.0.0.0:8080에서 받아 layout.IdentityPrefix로 시작하는 경로는 접두사를 제거한 경로로 Kratos에, layout.ToConsent인 경로는
// 경로 그대로 승인 서비스에, 그 밖은 경로 그대로 Hydra로 전달한다. layout.AdminPrefix 하위 요청(대소문자 구분 없음)은 Kratos
// 공개 API로 전달하지 않고 404로 응답한다(토큰을 확인하는 관리 경로를 설정하면 그 경로의 요청은 제외). Kratos로 가는 요청 중
// policy 서비스가 검사하는 요청(kratosUncheckedRoute 밖의 요청)은 전달하기 전에 ext_proc로 policy 서비스를 호출하고, policy
// 서비스에 연결할 수 없으면 전달하지 않는다. 그 밖의 Kratos 요청과 Hydra, 승인 서비스로 가는 요청은 policy 서비스를 호출하지 않는다.
// policy 서비스에는 source.address(X-Forwarded-For가 없으면 클라이언트가 연결한 주소)도 보낸다. router는 x-envoy-* 헤더를
// 추가하지 않는다.
//
// Kratos로 가는 요청은 Host를 Kratos 주소로 바꾸고 layout.KratosRemovedHeaders와 Settings.ForwardHeaders에 없는
// policy.ClientAddressHeaders를 제거하며, 설정 변경의 GET 이외 요청은
// layout.SettingsSubmitRemovedHeaders도 제거한다. 연결은 3초, 응답은 15초까지 기다린다.
// 리다이렉트는 따라가지 않고 그대로 반환한다. Kratos로 가는 요청은 본문을 1 MiB까지 모두 받은 뒤에 policy 서비스를 호출하고,
// 초과하면 413으로 응답한다.
//
// 요청은 수신 시작부터 Kratos·Hydra로 전달 완료까지(policy 서비스 대기 시간 포함) 60초 안에 끝나야 하고, 초과하면 408로 응답한다.
//
// Envoy는 policy 서비스(gRPC 상태 확인), 승인 서비스, Kratos, Hydra(GET layout.UpstreamHealthPath)를 검사하고, :path가
// layout.HealthPath인 요청에는 policy 서비스를 호출하지 않고 직접 응답한다(네 대상이 모두 정상이면 200, 아니면 503). 대상이 비정상이어도 그 대상으로
// 가는 요청은 전과 같이 전달한다(대상마다 호스트가 하나라 패닉 임계값 아래에서 모든 호스트로 보낸다).
//
// Settings의 선택 기능: 헤더 값 확인(origin.go), CORS(cors.go), 관리 리스너와 토큰을 확인하는 관리 경로(admin.go).
package envoyconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	endpointv3 "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	bufferv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
	corsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/cors/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	healthcheckv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/health_check/v3"
	routerv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const (
	bufferFilter = "envoy.filters.http.buffer"
	pathHeader   = ":path"
	// 리스너와 그 HTTP 통계, 경로 설정의 이름.
	ingressName = "ingress"
	// 클러스터 이름.
	kratosName  = "kratos"
	hydraName   = "hydra"
	policyName  = "policy"
	consentName = "consent"
)

// Settings는 배포마다 다른 Envoy 설정 값이다. 빈 값이면 deploy/envoy.json과 같은 설정을 만든다.
type Settings struct {
	// OriginHeader가 비어 있지 않으면 공개 리스너는 OriginHeader 헤더의 값이 OriginValue인 요청만 처리하고, 그 밖의
	// 요청에는 403으로 응답한다(layout.HealthPath 제외). Kratos와 Hydra로 전달하기 전에 이 헤더를 제거한다.
	// OriginHeader는 소문자다
	OriginHeader, OriginValue string
	// CORSOrigins가 비어 있지 않으면 이 출처의 교차 출처 요청을 허용한다(corsPolicy). 비어 있으면 CORS 응답 헤더를 붙이지 않는다
	CORSOrigins []string
	// AdminListener가 true이면 관리 리스너(adminListener)를 둔다
	AdminListener bool
	// AdminJWT가 nil이 아니면 공개 리스너에 토큰을 확인하는 관리 경로(tokenAdminRoutes)를 둔다
	AdminJWT *AdminJWT
	// ForwardHeaders는 policy.ClientAddressHeaders 중 Kratos로 전달하는 헤더의 소문자 이름이다(policy.ParseForwardHeaders).
	// 나머지는 Kratos로 가는 요청에서 제거한다
	ForwardHeaders map[string]bool
}

// Render는 s로 만든 부트스트랩 설정을 들여쓴 JSON으로 반환한다.
func Render(s Settings) ([]byte, error) {
	out, err := protojson.Marshal(bootstrap(s))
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

func bootstrap(s Settings) *bootstrapv3.Bootstrap {
	listeners := []*listenerv3.Listener{listener(s)}
	clusters := []*clusterv3.Cluster{kratosCluster(), hydraCluster(), policyCluster(), consentCluster()}
	if s.AdminListener {
		listeners = append(listeners, adminListener())
	}
	if s.AdminListener || s.AdminJWT != nil {
		clusters = append(clusters, kratosAdminCluster())
	}
	if s.AdminJWT != nil {
		clusters = append(clusters, jwksCluster(s.AdminJWT.JWKSURI))
	}
	return &bootstrapv3.Bootstrap{
		StaticResources: &bootstrapv3.Bootstrap_StaticResources{Listeners: listeners, Clusters: clusters},
	}
}

func listener(s Settings) *listenerv3.Listener {
	// policy 서비스에 묻는 ext_proc보다 앞에서 응답한다
	filters := []*hcmv3.HttpFilter{{Name: "envoy.filters.http.health_check", ConfigType: typed(healthEndpoint())}}
	if s.OriginHeader != "" {
		filters = append(filters, originFilter(s.OriginHeader, s.OriginValue))
	}
	if len(s.CORSOrigins) > 0 {
		// 사전 요청은 요청 제한과 policy 서비스보다 앞에서 응답한다
		filters = append(filters, &hcmv3.HttpFilter{Name: corsFilter, ConfigType: typed(&corsv3.Cors{})})
	}
	if s.AdminJWT != nil {
		filters = append(filters, tokenFilters(s.AdminJWT)...)
	}
	filters = append(filters,
		&hcmv3.HttpFilter{Name: bufferFilter, ConfigType: typed(&bufferv3.Buffer{
			MaxRequestBytes: wrapperspb.UInt32(layout.KratosMaxRequestBytes),
		})},
		&hcmv3.HttpFilter{Name: extProcFilter, ConfigType: typed(extProc())},
		&hcmv3.HttpFilter{Name: "envoy.filters.http.router", ConfigType: typed(&routerv3.Router{SuppressEnvoyHeaders: true})},
	)
	manager := &hcmv3.HttpConnectionManager{
		StatPrefix:     ingressName,
		NormalizePath:  wrapperspb.Bool(true),
		RequestTimeout: durationpb.New(layout.RequestTimeout),
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: routes(s)},
		HttpFilters:    filters,
	}
	return httpListener(ingressName, socketAddress(layout.ListenHost, layout.ListenPort), manager)
}

// httpListener는 address에서 받아 manager로 처리하는 리스너다.
func httpListener(name string, address *corev3.Address, manager *hcmv3.HttpConnectionManager) *listenerv3.Listener {
	return &listenerv3.Listener{
		Name:    name,
		Address: address,
		FilterChains: []*listenerv3.FilterChain{{
			Filters: []*listenerv3.Filter{{
				Name:       "envoy.filters.network.http_connection_manager",
				ConfigType: &listenerv3.Filter_TypedConfig{TypedConfig: mustAny(manager)},
			}},
		}},
	}
}

func routes(s Settings) *routev3.RouteConfiguration {
	hydra := route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: "/"}}, hydraName)
	// Hydra로 가는 요청은 policy 서비스를 거치지 않고 본문을 모으지 않은 채 그대로 흘려 넘긴다
	hydra.TypedPerFilterConfig = map[string]*anypb.Any{
		extProcFilter: extProcDisabled(),
		bufferFilter:  mustAny(&bufferv3.BufferPerRoute{Override: &bufferv3.BufferPerRoute_Disabled{Disabled: true}}),
	}
	removed := kratosRemovedHeaders(s.ForwardHeaders)
	list := append(
		[]*routev3.Route{settingsSubmitRoute(removed), kratosUncheckedRoute(removed), kratosRoute(removed)},
		append(consentRoutes(), hydra)...,
	)
	// layout.AdminPrefix 하위 요청은 Kratos 공개 API로 전달하지 않는다
	if s.AdminJWT != nil {
		list = append(tokenAdminRoutes(s.AdminJWT), list...)
	} else {
		list = append([]*routev3.Route{adminNotFound()}, list...)
	}
	host := &routev3.VirtualHost{
		Name:    "all",
		Domains: []string{"*"},
		Routes:  list,
	}
	if s.OriginHeader != "" {
		host.RequestHeadersToRemove = []string{s.OriginHeader}
	}
	if len(s.CORSOrigins) > 0 {
		host.TypedPerFilterConfig = map[string]*anypb.Any{corsFilter: mustAny(corsPolicy(s.CORSOrigins))}
	}
	return &routev3.RouteConfiguration{
		Name:         ingressName,
		VirtualHosts: []*routev3.VirtualHost{host},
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

// kratosRemovedHeaders는 Kratos로 가는 요청에서 제거하는 헤더다: layout.KratosRemovedHeaders와 forward에 없는
// policy.ClientAddressHeaders.
func kratosRemovedHeaders(forward map[string]bool) []string {
	removed := slices.Clone(layout.KratosRemovedHeaders)
	for _, name := range policy.ClientAddressHeaders {
		if !forward[name] {
			removed = append(removed, name)
		}
	}
	return removed
}

// kratosRoute는 layout.IdentityPrefix 하위 요청을 접두사를 뗀 경로로 Kratos에 전달하고 removed 헤더를 제거하는 경로다.
func kratosRoute(removed []string) *routev3.Route {
	r := route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: layout.IdentityPrefix}}, kratosName)
	action := r.GetRoute()
	action.PrefixRewrite = "/"
	action.HostRewriteSpecifier = &routev3.RouteAction_HostRewriteLiteral{
		HostRewriteLiteral: net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort)),
	}
	action.Timeout = durationpb.New(layout.KratosResponseTimeout)
	r.RequestHeadersToRemove = slices.Clone(removed)
	return r
}

// kratosUncheckedRoute는 policy 서비스가 검사하지 않는 Kratos 요청을 policy 서비스를 거치지 않고 전달하는 경로다. 메서드가
// POST·PUT·PATCH·DELETE가 아니고 경로가 셀프서비스 제출 경로가 아닌 요청이다(세션 조회, 플로우 생성·조회 등). policy 서비스는
// 제출 경로를 접두사 뒤의 경로를 소문자로 바꾸고 끝 슬래시를 뗀 값으로 비교하므로, 여기서는 대소문자 구분 없이 끝 슬래시를
// 허용하고, 소문자 변환 결과가 달라질 수 있는 ASCII 밖의 문자가 있는 경로는 policy 서비스로 보낸다.
func kratosUncheckedRoute(removed []string) *routev3.Route {
	r := kratosRoute(removed)
	var submits []string
	for _, p := range []string{
		layout.SettingsSubmitPath, layout.LoginSubmitPath, layout.RegistrationSubmitPath,
		layout.VerificationSubmitPath, layout.RecoverySubmitPath,
	} {
		submits = append(submits, regexp.QuoteMeta(strings.TrimPrefix(p, "/")))
	}
	submit := regexp.QuoteMeta(layout.IdentityPrefix) + "(?i:" + strings.Join(submits, "|") + `)/*(\?(?s:.*))?`
	r.Match.Headers = []*routev3.HeaderMatcher{
		invert(regexHeader(":method", "POST|PUT|PATCH|DELETE")),
		invert(regexHeader(pathHeader, submit)),
		regexHeader(pathHeader, `[\x21-\x7e]*`),
	}
	r.TypedPerFilterConfig = map[string]*anypb.Any{extProcFilter: extProcDisabled()}
	return r
}

func invert(m *routev3.HeaderMatcher) *routev3.HeaderMatcher {
	m.InvertMatch = true
	return m
}

// settingsSubmitRoute는 설정 변경의 GET 이외 요청을 받는 Kratos 경로다. policy 서비스와 같이 접두사 뒤의 경로를 대소문자 구분 없이,
// 끝 슬래시를 무시하고 layout.SettingsSubmitPath와 비교한다.
func settingsSubmitRoute(removed []string) *routev3.Route {
	r := kratosRoute(removed)
	submit := regexp.QuoteMeta(strings.TrimPrefix(layout.SettingsSubmitPath, "/"))
	settings := regexp.QuoteMeta(layout.IdentityPrefix) + "(?i:" + submit + `)/*(\?.*)?`
	r.Match.Headers = []*routev3.HeaderMatcher{
		{
			Name: ":method",
			HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: &matcherv3.StringMatcher{
				MatchPattern: &matcherv3.StringMatcher_Exact{Exact: http.MethodGet},
			}},
			InvertMatch: true,
		},
		{
			Name: pathHeader,
			HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: &matcherv3.StringMatcher{
				MatchPattern: &matcherv3.StringMatcher_SafeRegex{SafeRegex: &matcherv3.RegexMatcher{Regex: settings}},
			}},
		},
	}
	r.RequestHeadersToRemove = append(r.RequestHeadersToRemove, layout.SettingsSubmitRemovedHeaders...)
	return r
}

// consentRoutes는 layout.ConsentPath(정확히 같은 경로)와 그 하위 경로를 경로 그대로 승인 서비스로 전달하는 경로다(대소문자 구분).
// policy 서비스를 거치지 않는다.
func consentRoutes() []*routev3.Route {
	exact := route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Path{Path: layout.ConsentPath}}, consentName)
	below := route(
		&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: layout.ConsentPath + "/"}}, consentName,
	)
	for _, r := range []*routev3.Route{exact, below} {
		r.GetRoute().Timeout = durationpb.New(layout.ConsentResponseTimeout)
		r.TypedPerFilterConfig = map[string]*anypb.Any{extProcFilter: extProcDisabled()}
	}
	return []*routev3.Route{exact, below}
}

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

// healthEndpoint는 :path가 layout.HealthPath인 요청에 넘기지 않고 직접 응답하는 필터 설정이다. 네 클러스터의 호스트가 모두
// 정상이면 200, 아니면 503이다.
func healthEndpoint() *healthcheckv3.HealthCheck {
	all := &typev3.Percent{Value: 100}
	return &healthcheckv3.HealthCheck{
		PassThroughMode: wrapperspb.Bool(false),
		Headers: []*routev3.HeaderMatcher{{
			Name: pathHeader,
			HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: &matcherv3.StringMatcher{
				MatchPattern: &matcherv3.StringMatcher_Exact{Exact: layout.HealthPath},
			}},
		}},
		ClusterMinHealthyPercentages: map[string]*typev3.Percent{
			kratosName: all, hydraName: all, policyName: all, consentName: all,
		},
	}
}

// healthCheck는 layout의 간격·제한 시간·횟수로 검사하는 설정이다. 요청이 없는 클러스터도 같은 간격으로 검사한다.
func healthCheck() *corev3.HealthCheck {
	return &corev3.HealthCheck{
		Timeout:            durationpb.New(layout.HealthCheckTimeout),
		Interval:           durationpb.New(layout.HealthCheckInterval),
		NoTrafficInterval:  durationpb.New(layout.HealthCheckInterval),
		UnhealthyThreshold: wrapperspb.UInt32(layout.HealthCheckUnhealthyAt),
		HealthyThreshold:   wrapperspb.UInt32(layout.HealthCheckHealthyAt),
	}
}

func httpHealthCheck() *corev3.HealthCheck {
	h := healthCheck()
	h.HealthChecker = &corev3.HealthCheck_HttpHealthCheck_{HttpHealthCheck: &corev3.HealthCheck_HttpHealthCheck{
		Path: layout.UpstreamHealthPath,
	}}
	return h
}

// 요청 헤더는 항상 보내고, 나머지 단계는 policy 서비스가 요청 헤더에 답하면서 요청마다 켠다(mode_override).
func extProc() *extprocv3.ExternalProcessor {
	return &extprocv3.ExternalProcessor{
		GrpcService: &corev3.GrpcService{
			TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{ClusterName: policyName}},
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
		MessageTimeout:    durationpb.New(layout.MessageTimeout),
		RequestAttributes: []string{"source.address"},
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

func typed(m proto.Message) *hcmv3.HttpFilter_TypedConfig {
	return &hcmv3.HttpFilter_TypedConfig{TypedConfig: mustAny(m)}
}

// mustAny는 m을 Any로 감싼다. 이 패키지가 만드는 메시지는 항상 직렬화할 수 있으므로 실패하면 패닉한다.
func mustAny(m proto.Message) *anypb.Any {
	a, err := anypb.New(m)
	if err != nil {
		panic(errors.Join(errors.New("메시지를 Any로 변환할 수 없음"), err))
	}
	return a
}
