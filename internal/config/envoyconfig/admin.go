package envoyconfig

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	rbacconfigv3 "github.com/envoyproxy/go-control-plane/envoy/config/rbac/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	bufferv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	jwtv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/jwt_authn/v3"
	rbacv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
	routerv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// AdminJWT는 공개 리스너의 관리 경로가 요구하는 토큰의 조건이다. Authorization: Bearer 토큰의 서명을 JWKSURI의 키로 확인하고
// iss가 Issuer, aud에 Audience가 있으며 만료되지 않았고 sub가 Subjects 중 하나여야 한다.
type AdminJWT struct {
	Issuer, JWKSURI, Audience string
	Subjects                  []string
}

// 이름.
const (
	schemeHTTP      = "http"
	schemeHTTPS     = "https"
	adminName       = "admin"
	kratosAdminName = "kratos_admin"
	jwksName        = "admin_jwks"
	jwtFilter       = "envoy.filters.http.jwt_authn"
	subjectFilter   = "admin_subject"
	extProcFilter   = "envoy.filters.http.ext_proc"
	// jwtPayload는 jwt_authn이 확인한 토큰의 내용을 담는 동적 메타데이터 키다.
	jwtPayload = "jwt_payload"
	// systemCAFile은 Envoy 이미지의 CA 인증서 묶음이다. https JWKS 주소의 인증서를 이것으로 확인한다.
	systemCAFile = "/etc/ssl/certs/ca-certificates.crt"
)

// JWKS 요청의 제한 시간, 키를 다시 받는 간격, 받지 못했을 때 다시 시도하는 간격.
const (
	jwksTimeout       = 5 * time.Second
	jwksCacheDuration = 10 * time.Minute
	jwksRetryInterval = 2 * time.Second
)

// adminRoutes는 layout.AdminOperations의 요청을 Kratos 관리 API로 전달하는 경로와, 그 밖의 layout.AdminPrefix 하위 요청(대소문자
// 구분 없음)에 404로 응답하는 경로다. perRoute는 각 경로의 필터별 설정이다.
func adminRoutes(perRoute map[string]*anypb.Any) []*routev3.Route {
	var list []*routev3.Route
	for _, op := range layout.AdminOperations {
		r := route(&routev3.RouteMatch{
			PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: layout.AdminPrefix},
			Headers: []*routev3.HeaderMatcher{
				exactHeader(":method", op.Method),
				regexHeader(pathHeader, layout.AdminPathRegex(op)),
			},
		}, kratosAdminName)
		r.GetRoute().PrefixRewrite = "/admin/"
		r.GetRoute().Timeout = durationpb.New(layout.KratosResponseTimeout)
		r.TypedPerFilterConfig = perRoute
		list = append(list, r)
	}
	return append(list, adminNotFound())
}

// adminNotFound는 layout.AdminPrefix 하위 요청(대소문자 구분 없음)에 전달하지 않고 404로 응답하는 경로다.
func adminNotFound() *routev3.Route {
	return &routev3.Route{
		Match: &routev3.RouteMatch{
			PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: layout.AdminPrefix},
			CaseSensitive: wrapperspb.Bool(false),
		},
		Action: &routev3.Route_DirectResponse{DirectResponse: &routev3.DirectResponseAction{Status: http.StatusNotFound}},
		// 응답만 하므로 policy 서비스를 호출하지 않는다
		TypedPerFilterConfig: map[string]*anypb.Any{extProcFilter: extProcDisabled()},
	}
}

func exactHeader(name, value string) *routev3.HeaderMatcher {
	return headerMatcher(name, &matcherv3.StringMatcher{MatchPattern: &matcherv3.StringMatcher_Exact{Exact: value}})
}

func regexHeader(name, regex string) *routev3.HeaderMatcher {
	return headerMatcher(name, &matcherv3.StringMatcher{
		MatchPattern: &matcherv3.StringMatcher_SafeRegex{SafeRegex: &matcherv3.RegexMatcher{Regex: regex}},
	})
}

func headerMatcher(name string, m *matcherv3.StringMatcher) *routev3.HeaderMatcher {
	return &routev3.HeaderMatcher{Name: name, HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: m}}
}

func extProcDisabled() *anypb.Any {
	return mustAny(&extprocv3.ExtProcPerRoute{Override: &extprocv3.ExtProcPerRoute_Disabled{Disabled: true}})
}

// tokenAdminRoutes는 공개 리스너의 관리 경로다. 전달하는 경로는 토큰을 확인하고(jwtFilter, subjectFilter) policy 서비스와
// 본문 버퍼를 거치지 않는다.
func tokenAdminRoutes(j *AdminJWT) []*routev3.Route {
	var principals []*rbacconfigv3.Principal
	for _, sub := range j.Subjects {
		principals = append(principals, &rbacconfigv3.Principal{Identifier: &rbacconfigv3.Principal_SourcedMetadata{
			SourcedMetadata: &rbacconfigv3.SourcedMetadata{MetadataMatcher: &matcherv3.MetadataMatcher{
				Filter: jwtFilter,
				Path: []*matcherv3.MetadataMatcher_PathSegment{
					{Segment: &matcherv3.MetadataMatcher_PathSegment_Key{Key: jwtPayload}},
					{Segment: &matcherv3.MetadataMatcher_PathSegment_Key{Key: "sub"}},
				},
				Value: &matcherv3.ValueMatcher{MatchPattern: &matcherv3.ValueMatcher_StringMatch{
					StringMatch: &matcherv3.StringMatcher{MatchPattern: &matcherv3.StringMatcher_Exact{Exact: sub}},
				}},
			}},
		}})
	}
	return adminRoutes(map[string]*anypb.Any{
		jwtFilter: mustAny(&jwtv3.PerRouteConfig{
			RequirementSpecifier: &jwtv3.PerRouteConfig_RequirementName{RequirementName: adminName},
		}),
		subjectFilter: mustAny(&rbacv3.RBACPerRoute{Rbac: &rbacv3.RBAC{Rules: &rbacconfigv3.RBAC{
			Action: rbacconfigv3.RBAC_ALLOW,
			Policies: map[string]*rbacconfigv3.Policy{"admin-subject": {
				Permissions: []*rbacconfigv3.Permission{{Rule: &rbacconfigv3.Permission_Any{Any: true}}},
				Principals:  principals,
			}},
		}}}),
		extProcFilter: extProcDisabled(),
		bufferFilter:  mustAny(&bufferv3.BufferPerRoute{Override: &bufferv3.BufferPerRoute_Disabled{Disabled: true}}),
	})
}

// tokenFilters는 공개 리스너의 관리 경로에서 토큰을 확인하는 필터다. 경로별 설정이 없는 경로에서는 아무것도 하지 않는다.
func tokenFilters(j *AdminJWT) []*hcmv3.HttpFilter {
	provider := &jwtv3.JwtProvider{
		Issuer:    j.Issuer,
		Audiences: []string{j.Audience},
		JwksSourceSpecifier: &jwtv3.JwtProvider_RemoteJwks{RemoteJwks: &jwtv3.RemoteJwks{
			HttpUri: &corev3.HttpUri{
				Uri:              j.JWKSURI,
				HttpUpstreamType: &corev3.HttpUri_Cluster{Cluster: jwksName},
				Timeout:          durationpb.New(jwksTimeout),
			},
			CacheDuration: durationpb.New(jwksCacheDuration),
			AsyncFetch: &jwtv3.JwksAsyncFetch{
				FastListener:          true,
				FailedRefetchDuration: durationpb.New(jwksRetryInterval),
			},
		}},
		// 확인한 토큰은 Kratos로 전달하지 않는다
		Forward:           false,
		PayloadInMetadata: jwtPayload,
	}
	return []*hcmv3.HttpFilter{
		{Name: jwtFilter, ConfigType: typed(&jwtv3.JwtAuthentication{
			Providers: map[string]*jwtv3.JwtProvider{adminName: provider},
			RequirementMap: map[string]*jwtv3.JwtRequirement{adminName: {
				RequiresType: &jwtv3.JwtRequirement_ProviderName{ProviderName: adminName},
			}},
		})},
		// 규칙이 없으면 검사하지 않는다. 관리 경로의 경로별 설정이 sub를 검사한다
		{Name: subjectFilter, ConfigType: typed(&rbacv3.RBAC{})},
	}
}

// jwksCluster는 JWKS 주소의 호스트로 가는 클러스터다. https이면 TLS로 연결하고 systemCAFile로 인증서를 확인한다.
// uri는 FromEnv가 확인한 http, https 주소다.
func jwksCluster(uri string) *clusterv3.Cluster {
	u, _ := url.Parse(uri)
	port := u.Port()
	if port == "" {
		port = map[string]string{schemeHTTP: "80", schemeHTTPS: "443"}[u.Scheme]
	}
	n, _ := strconv.ParseUint(port, 10, 16)
	c := cluster(jwksName, u.Hostname(), uint32(n))
	c.ConnectTimeout = durationpb.New(jwksTimeout)
	if net.ParseIP(u.Hostname()) == nil {
		c.ClusterDiscoveryType = &clusterv3.Cluster_Type{Type: clusterv3.Cluster_LOGICAL_DNS}
	}
	if u.Scheme == schemeHTTPS {
		c.TransportSocket = &corev3.TransportSocket{
			Name: "envoy.transport_sockets.tls",
			ConfigType: &corev3.TransportSocket_TypedConfig{TypedConfig: mustAny(&tlsv3.UpstreamTlsContext{
				Sni: u.Hostname(),
				CommonTlsContext: &tlsv3.CommonTlsContext{ValidationContextType: &tlsv3.CommonTlsContext_ValidationContext{
					ValidationContext: &tlsv3.CertificateValidationContext{
						TrustedCa: &corev3.DataSource{Specifier: &corev3.DataSource_Filename{Filename: systemCAFile}},
						MatchTypedSubjectAltNames: []*tlsv3.SubjectAltNameMatcher{{
							SanType: tlsv3.SubjectAltNameMatcher_DNS,
							Matcher: &matcherv3.StringMatcher{MatchPattern: &matcherv3.StringMatcher_Exact{Exact: u.Hostname()}},
						}},
					},
				}},
			}),
			}}
	}
	return c
}

// adminListener는 layout.AdminOperations의 요청만 Kratos 관리 API로 전달하고 그 밖의 요청에는 404로 응답하는 관리 리스너다.
// policy 서비스, 요청 제한, 헤더 값 확인을 거치지 않는다.
func adminListener() *listenerv3.Listener {
	routes := adminRoutes(nil)
	// 관리 리스너에는 policy 서비스 필터가 없으므로 경로별 설정이 필요 없다
	routes[len(routes)-1].TypedPerFilterConfig = nil
	routes = append(routes, &routev3.Route{
		Match:  &routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: "/"}},
		Action: &routev3.Route_DirectResponse{DirectResponse: &routev3.DirectResponseAction{Status: http.StatusNotFound}},
	})
	manager := &hcmv3.HttpConnectionManager{
		StatPrefix:     adminName,
		NormalizePath:  wrapperspb.Bool(true),
		RequestTimeout: durationpb.New(layout.RequestTimeout),
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: &routev3.RouteConfiguration{
			Name:         adminName,
			VirtualHosts: []*routev3.VirtualHost{{Name: adminName, Domains: []string{"*"}, Routes: routes}},
		}},
		HttpFilters: []*hcmv3.HttpFilter{
			{Name: "envoy.filters.http.router", ConfigType: typed(&routerv3.Router{SuppressEnvoyHeaders: true})},
		},
	}
	return httpListener(adminName, socketAddress(layout.AdminListenHost, layout.AdminListenPort), manager)
}

func kratosAdminCluster() *clusterv3.Cluster {
	c := cluster(kratosAdminName, layout.KratosAdminHost, layout.KratosAdminPort)
	c.ConnectTimeout = durationpb.New(layout.KratosConnectTimeout)
	return c
}
