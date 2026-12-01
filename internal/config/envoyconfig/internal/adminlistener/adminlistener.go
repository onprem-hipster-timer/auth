// Package adminlistener는 관리 리스너와, 공개 리스너의 관리 경로가 요구하는 토큰 확인이다.
package adminlistener

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	rbacconfigv3 "github.com/envoyproxy/go-control-plane/envoy/config/rbac/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	jwtv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/jwt_authn/v3"
	rbacv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/route"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 이름.
const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
	// Name은 관리 리스너와 그 HTTP 통계, 경로 설정의 이름이다.
	Name          = "admin"
	jwksName      = "admin_jwks"
	jwtFilter     = "envoy.filters.http.jwt_authn"
	subjectFilter = "admin_subject"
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

// TokenRoutes는 공개 리스너의 관리 경로다. 토큰의 sub가 subjects 중 하나여야 한다. 전달하는 경로는 토큰을 확인하고(jwtFilter, subjectFilter) policy 서비스를
// 거치지 않는다.
func TokenRoutes(subjects []string) []*routev3.Route {
	var principals []*rbacconfigv3.Principal
	for _, sub := range subjects {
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
	return route.AdminOperations(map[string]*anypb.Any{
		jwtFilter: typedconfig.Any(&jwtv3.PerRouteConfig{
			RequirementSpecifier: &jwtv3.PerRouteConfig_RequirementName{RequirementName: Name},
		}),
		subjectFilter: typedconfig.Any(&rbacv3.RBACPerRoute{Rbac: &rbacv3.RBAC{Rules: &rbacconfigv3.RBAC{
			Action: rbacconfigv3.RBAC_ALLOW,
			Policies: map[string]*rbacconfigv3.Policy{"admin-subject": {
				Permissions: []*rbacconfigv3.Permission{{Rule: &rbacconfigv3.Permission_Any{Any: true}}},
				Principals:  principals,
			}},
		}}}),
		httpfilter.ExtProcName: httpfilter.ExtProcDisabled(),
	})
}

// TokenFilters는 공개 리스너의 관리 경로에서 iss가 issuer, aud에 audience가 있고 jwksURI의 키로 서명한 토큰을 확인하는
// 필터다. 경로별 설정이 없는 경로에서는 아무것도 하지 않는다.
func TokenFilters(issuer, jwksURI, audience string) []*hcmv3.HttpFilter {
	provider := &jwtv3.JwtProvider{
		Issuer:    issuer,
		Audiences: []string{audience},
		JwksSourceSpecifier: &jwtv3.JwtProvider_RemoteJwks{RemoteJwks: &jwtv3.RemoteJwks{
			HttpUri: &corev3.HttpUri{
				Uri:              jwksURI,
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
		typedconfig.Filter(jwtFilter, &jwtv3.JwtAuthentication{
			Providers: map[string]*jwtv3.JwtProvider{Name: provider},
			RequirementMap: map[string]*jwtv3.JwtRequirement{Name: {
				RequiresType: &jwtv3.JwtRequirement_ProviderName{ProviderName: Name},
			}},
		}),
		// 규칙이 없으면 검사하지 않는다. 관리 경로의 경로별 설정이 sub를 검사한다
		typedconfig.Filter(subjectFilter, &rbacv3.RBAC{}),
	}
}

// JWKSCluster는 JWKS 주소의 호스트로 가는 클러스터다. https이면 TLS로 연결하고 systemCAFile로 인증서를 확인한다.
// uri는 envoyconfig.FromEnv가 확인한 http, https 주소다.
func JWKSCluster(uri string) *clusterv3.Cluster {
	u, _ := url.Parse(uri)
	port := u.Port()
	if port == "" {
		port = map[string]string{schemeHTTP: "80", schemeHTTPS: "443"}[u.Scheme]
	}
	n, _ := strconv.ParseUint(port, 10, 16)
	c := cluster.Static(jwksName, u.Hostname(), uint32(n))
	c.ConnectTimeout = durationpb.New(jwksTimeout)
	if net.ParseIP(u.Hostname()) == nil {
		c.ClusterDiscoveryType = &clusterv3.Cluster_Type{Type: clusterv3.Cluster_LOGICAL_DNS}
	}
	if u.Scheme == schemeHTTPS {
		c.TransportSocket = &corev3.TransportSocket{
			Name: "envoy.transport_sockets.tls",
			ConfigType: &corev3.TransportSocket_TypedConfig{TypedConfig: typedconfig.Any(&tlsv3.UpstreamTlsContext{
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

// Manager는 layout.AdminOperations의 요청만 Kratos 관리 API로 전달하고 그 밖의 요청에는 404로 응답하는 관리 리스너의 HTTP 처리다.
// 요청 본문은 공개 리스너와 같은 상한(httpfilter.RequestBodyLimit)을 넘으면 413으로 응답한다. policy 서비스, 요청 제한, 헤더 값 확인을
// 거치지 않는다.
func Manager() *hcmv3.HttpConnectionManager {
	routes := route.AdminOperations(nil)
	// 관리 리스너에는 policy 서비스 필터가 없으므로 경로별 설정이 필요 없다
	routes[len(routes)-1].TypedPerFilterConfig = nil
	routes = append(routes, &routev3.Route{
		Match:  &routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: "/"}},
		Action: &routev3.Route_DirectResponse{DirectResponse: &routev3.DirectResponseAction{Status: http.StatusNotFound}},
	})
	return &hcmv3.HttpConnectionManager{
		StatPrefix:     Name,
		NormalizePath:  wrapperspb.Bool(true),
		RequestTimeout: durationpb.New(layout.RequestTimeout),
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: &routev3.RouteConfiguration{
			Name:         Name,
			VirtualHosts: []*routev3.VirtualHost{{Name: Name, Domains: []string{"*"}, Routes: routes}},
		}},
		HttpFilters: []*hcmv3.HttpFilter{accesslog.PathRecorder(), httpfilter.RequestBodyLimit(), httpfilter.Router()},
		AccessLog:   accesslog.Config(Name),
	}
}
