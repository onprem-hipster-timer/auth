package envoyconfig

import (
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	bufferv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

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
// layout.ClientAddressHeaders.
func kratosRemovedHeaders(forward map[string]bool) []string {
	removed := slices.Clone(layout.KratosRemovedHeaders)
	for _, name := range layout.ClientAddressHeaders {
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
