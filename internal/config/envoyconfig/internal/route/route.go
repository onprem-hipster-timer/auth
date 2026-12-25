// Package route는 공개 리스너의 경로다. 요청을 Kratos, Hydra, 인가 서비스 중 어디로 보낼지, 경로마다 어느 필터를 거칠지,
// 전달하기 전에 어떤 헤더를 지울지 정한다. Hydra로는 layout에 적은 경로만 전달하고, 어느 경로에도 맞지 않는 요청에는 404로 응답한다.
package route

import (
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// PublicHost는 공개 리스너의 모든 요청을 받는 가상 호스트다. admin은 layout.AdminPrefix 하위 요청을 받는 경로이고, 비어 있으면
// 그 요청에 404로 응답한다(AdminNotFound).
func PublicHost(o Options, admin []*routev3.Route) *routev3.VirtualHost {
	settings, kratos := settingsSubmitRoute(), kratosRoute()
	if o.LimitAddresses {
		settings.Metadata, kratos.Metadata = httpfilter.AddressLimitRoute(), httpfilter.AddressLimitRoute()
	}
	list := slices.Concat(
		[]*routev3.Route{settings, kratosUncheckedRoute(), kratos}, consentRoutes(),
		[]*routev3.Route{readyRoute(o)}, hydraRewrittenRoutes(o), []*routev3.Route{hydraDirectRoute(o), notFound()},
	)
	// layout.AdminPrefix 하위 요청은 Kratos 공개 API로 전달하지 않는다
	if len(admin) > 0 {
		list = append(admin, list...)
	} else {
		list = append([]*routev3.Route{AdminNotFound()}, list...)
	}
	host := &routev3.VirtualHost{
		Name:    "all",
		Domains: []string{"*"},
		Routes:  list,
	}
	if o.OriginHeader != "" {
		host.RequestHeadersToRemove = []string{o.OriginHeader}
	}
	if len(o.CORSOrigins) > 0 {
		host.TypedPerFilterConfig = map[string]*anypb.Any{httpfilter.CORSName: httpfilter.CORSPolicy(o.CORSOrigins)}
	}
	return host
}

func route(match *routev3.RouteMatch, name string) *routev3.Route {
	return &routev3.Route{
		Match: match,
		Action: &routev3.Route_Route{Route: &routev3.RouteAction{
			ClusterSpecifier: &routev3.RouteAction_Cluster{Cluster: name},
		}},
	}
}

// notFound는 앞의 경로가 받지 않은 모든 요청에 전달하지 않고 404로 응답하는 경로다.
func notFound() *routev3.Route {
	return &routev3.Route{
		Match:  &routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: "/"}},
		Action: &routev3.Route_DirectResponse{DirectResponse: &routev3.DirectResponseAction{Status: http.StatusNotFound}},
		// 응답만 하므로 policy 서비스를 호출하지 않는다
		TypedPerFilterConfig: map[string]*anypb.Any{httpfilter.ExtProcName: httpfilter.ExtProcDisabled()},
	}
}

// kratosRoute는 layout.IdentityPrefix 하위 요청을 접두사를 뗀 경로로 Kratos에 전달하는 경로다.
func kratosRoute() *routev3.Route {
	prefix := &routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: layout.IdentityPrefix}}
	r := route(prefix, cluster.KratosName)
	action := r.GetRoute()
	action.PrefixRewrite = "/"
	action.HostRewriteSpecifier = &routev3.RouteAction_HostRewriteLiteral{
		HostRewriteLiteral: net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort)),
	}
	action.Timeout = durationpb.New(layout.KratosResponseTimeout)
	return r
}

// kratosUncheckedRoute는 policy 서비스가 검사하지 않는 Kratos 요청을 policy 서비스를 거치지 않고 전달하는 경로다. 메서드가
// POST·PUT·PATCH·DELETE가 아니고 경로가 셀프서비스 제출 경로가 아닌 요청이다(세션 조회, 플로우 생성·조회 등). policy 서비스는
// 제출 경로를 접두사 뒤의 경로를 소문자로 바꾸고 끝 슬래시를 뗀 값으로 비교하므로, 여기서는 대소문자 구분 없이 끝 슬래시를
// 허용하고, 소문자 변환 결과가 달라질 수 있는 ASCII 밖의 문자가 있는 경로는 policy 서비스로 보낸다.
func kratosUncheckedRoute() *routev3.Route {
	r := kratosRoute()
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
		invert(regexHeader(":path", submit)),
		regexHeader(":path", `[\x21-\x7e]*`),
	}
	r.TypedPerFilterConfig = map[string]*anypb.Any{httpfilter.ExtProcName: httpfilter.ExtProcDisabled()}
	return r
}

// settingsSubmitRoute는 설정 변경의 GET 이외 요청을 받는 Kratos 경로다. policy 서비스와 같이 접두사 뒤의 경로를 대소문자 구분 없이,
// 끝 슬래시를 무시하고 layout.SettingsSubmitPath와 비교한다.
func settingsSubmitRoute() *routev3.Route {
	r := kratosRoute()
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
			Name: ":path",
			HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: &matcherv3.StringMatcher{
				MatchPattern: &matcherv3.StringMatcher_SafeRegex{SafeRegex: &matcherv3.RegexMatcher{Regex: settings}},
			}},
		},
	}
	r.RequestHeadersToRemove = slices.Clone(layout.SettingsSubmitRemovedHeaders)
	return r
}

// hydraRewrittenRoute는 policy 서비스가 응답을 고치는 Hydra 경로(layout.HydraAuthPath, layout.DiscoveryPaths)를 policy 서비스를
// 거쳐 Hydra로 전달하는 경로다. token이 true이면 policy 서비스가 요청 본문을 고치는 토큰 엔드포인트(layout.HydraTokenPath)도 받는다.
func hydraRewrittenRoute(token bool) *routev3.Route {
	all := append([]string{layout.HydraAuthPath}, layout.DiscoveryPaths...)
	if token {
		all = append(all, layout.HydraTokenPath)
	}
	return hydraPathsRoute(all...)
}

// hydraRewrittenRoutes는 hydraRewrittenRoute(o.ClientIDMetadata)다. ClientIDMetadata와 LimitAddresses를 함께 켜면 인가
// 엔드포인트를 따로 떼어 주소별 요청 제한 표시를 붙인 경로를 앞에 둔다.
func hydraRewrittenRoutes(o Options) []*routev3.Route {
	if !o.ClientIDMetadata || !o.LimitAddresses {
		return []*routev3.Route{hydraRewrittenRoute(o.ClientIDMetadata)}
	}
	auth := hydraPathsRoute(layout.HydraAuthPath)
	auth.Metadata = httpfilter.AddressLimitRoute()
	return []*routev3.Route{auth, hydraPathsRoute(append(slices.Clone(layout.DiscoveryPaths), layout.HydraTokenPath)...)}
}

// hydraDirectRoute는 layout.HydraPaths를 policy 서비스를 거치지 않고 Hydra로 전달하는 경로다. o.ClientIDMetadata가 false이면
// policy 서비스가 요청을 고치지 않는 토큰 엔드포인트(layout.HydraTokenPath)도 받는다.
func hydraDirectRoute(o Options) *routev3.Route {
	paths := slices.Clone(layout.HydraPaths)
	if !o.ClientIDMetadata {
		paths = append(paths, layout.HydraTokenPath)
	}
	r := hydraPathsRoute(paths...)
	r.TypedPerFilterConfig = map[string]*anypb.Any{httpfilter.ExtProcName: httpfilter.ExtProcDisabled()}
	return r
}

// hydraPathsRoute는 paths를 Hydra로 전달하는 경로다(대소문자 구분). Hydra는 끝에 슬래시 하나를 붙인
// 경로에도 같게 응답하므로 그 경로도 받는다.
func hydraPathsRoute(paths ...string) *routev3.Route {
	var quoted []string
	for _, p := range paths {
		quoted = append(quoted, regexp.QuoteMeta(p))
	}
	regex := &matcherv3.RegexMatcher{Regex: "(" + strings.Join(quoted, "|") + ")/?"}
	return route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_SafeRegex{SafeRegex: regex}}, cluster.HydraName)
}

// readyRoute는 경로가 layout.ReadyPath인 요청(쿼리 문자열은 상관없음, 대소문자 구분)을 layout.AlivePath가 200인 상태일 때만
// (httpfilter.ReadyAlive) Kratos에 묻고(httpfilter.ReadyKratos), Kratos가 200으로 답하면 경로 그대로 Hydra로 전달하는 경로다. 모든
// 클라이언트의 요청을 합해 세고(httpfilter.ReadyLimit), 넘은 요청은 묻기 전에 429로 답한다. layout.AlivePath와 같이 policy
// 서비스와 앞단 프록시 확인(o.OriginHeader)을 거치지 않고, 주소별 요청 제한에 세지 않는다.
func readyRoute(o Options) *routev3.Route {
	r := route(&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Path{Path: layout.ReadyPath}}, cluster.HydraName)
	r.GetRoute().Timeout = durationpb.New(o.ReadyTimeout)
	r.TypedPerFilterConfig = map[string]*anypb.Any{
		httpfilter.ExtProcName:     httpfilter.ExtProcDisabled(),
		httpfilter.ReadyLimitName:  httpfilter.ReadyLimitEnabled(),
		httpfilter.ReadyAliveName:  httpfilter.ReadyCheckEnabled(),
		httpfilter.ReadyKratosName: httpfilter.ReadyCheckEnabled(),
	}
	if o.OriginHeader != "" {
		r.TypedPerFilterConfig[httpfilter.OriginName] = httpfilter.OriginDisabled()
	}
	return r
}

// consentRoutes는 layout.ConsentPath(정확히 같은 경로)와 그 하위 경로를 경로 그대로 인가 서비스로 전달하는 경로다(대소문자 구분).
// policy 서비스를 거치지 않는다.
func consentRoutes() []*routev3.Route {
	path := &routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Path{Path: layout.ConsentPath}}
	exact := route(path, cluster.ConsentName)
	below := route(
		&routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: layout.ConsentPath + "/"}}, cluster.ConsentName,
	)
	for _, r := range []*routev3.Route{exact, below} {
		r.GetRoute().Timeout = durationpb.New(layout.ConsentResponseTimeout)
		r.TypedPerFilterConfig = map[string]*anypb.Any{httpfilter.ExtProcName: httpfilter.ExtProcDisabled()}
	}
	return []*routev3.Route{exact, below}
}
