package route

import (
	"net/http"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ClientMetadataName은 클라이언트 정보 리스너와 그 HTTP 통계, 경로 설정의 이름이다.
const ClientMetadataName = "client_metadata"

// ClientMetadata는 클라이언트 정보 리스너의 경로 설정이다. 경로의 첫 세그먼트가 소문자 호스트인 GET 요청의 첫 세그먼트를 Host로 옮기고
// 나머지 경로와 쿼리를 그대로 전달한다. 그 밖의 요청에는 Envoy가 404로 응답한다. 요청한 쪽이 다른 주소로 다시 요청하지 않도록 응답의
// Location 헤더를 지운다.
//
// User-Agent가 layout.ClientDocumentUserAgent인 요청은 문서 요청이다. 포트를 받지 않고 layout.ClientDocumentTimeout까지 기다리며, 응답
// 본문을 모으지 않는다. 크기는 policy 서비스가 확인한다. 나머지는 키 요청이다. 호스트 뒤에 포트를 받고
// layout.ClientKeysTimeout까지 기다리며, 수를 센다(httpfilter.ClientKeysLimit).
//
// 키 요청의 Accept-Encoding은 identity로 바꾸고 응답의 Content-Encoding과 Retry-After 헤더는 지운다. Hydra는 Content-Encoding이 없는
// 본문의 압축을 풀지 않으므로 리스너가 센 본문 크기가 Hydra가 읽는 크기와 같다. Hydra는 Retry-After만큼 기다렸다가 다시 요청하므로
// 키 서버가 그 시간을 정하지 못하게 한다.
func ClientMetadata() *routev3.RouteConfiguration {
	agent := func() *routev3.HeaderMatcher { return exactHeader("user-agent", layout.ClientDocumentUserAgent) }
	document := clientMetadataRoute(`/[a-z0-9.-]+/.*`, agent(), layout.ClientDocumentTimeout)
	document.TypedPerFilterConfig = map[string]*anypb.Any{
		httpfilter.ClientMetadataBodyName: typedconfig.Any(&routev3.FilterConfig{Disabled: true}),
	}
	keys := clientMetadataRoute(`/[a-z0-9.-]+(:[0-9]+)?/.*`, invert(agent()), layout.ClientKeysTimeout)
	keys.TypedPerFilterConfig = map[string]*anypb.Any{httpfilter.ClientKeysLimitName: httpfilter.Enabled()}
	keys.RequestHeadersToAdd = []*corev3.HeaderValueOption{{
		Header:       &corev3.HeaderValue{Key: "accept-encoding", Value: "identity"},
		AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD,
	}}
	keys.ResponseHeadersToRemove = []string{"content-encoding", "retry-after"}
	return &routev3.RouteConfiguration{Name: ClientMetadataName, VirtualHosts: []*routev3.VirtualHost{{
		Name: ClientMetadataName, Domains: []string{"*"},
		RequestHeadersToRemove: []string{"x-forwarded-proto"}, ResponseHeadersToRemove: []string{"location"},
		Routes: []*routev3.Route{document, keys},
	}}}
}

// clientMetadataRoute는 쿼리를 뺀 경로가 path에, User-Agent가 agent에 맞는 GET 요청을 timeout까지 기다려 전달하는 경로다.
func clientMetadataRoute(path string, agent *routev3.HeaderMatcher, timeout time.Duration) *routev3.Route {
	return &routev3.Route{
		Match: &routev3.RouteMatch{
			PathSpecifier: &routev3.RouteMatch_SafeRegex{SafeRegex: &matcherv3.RegexMatcher{Regex: path}},
			Headers:       []*routev3.HeaderMatcher{exactHeader(":method", http.MethodGet), agent},
		},
		Action: &routev3.Route_Route{Route: &routev3.RouteAction{
			ClusterSpecifier:     &routev3.RouteAction_Cluster{Cluster: cluster.ClientMetadataName},
			Timeout:              durationpb.New(timeout),
			HostRewriteSpecifier: &routev3.RouteAction_HostRewritePathRegex{HostRewritePathRegex: rewrite(`^/([^/]+)/.*$`)},
			RegexRewrite:         rewrite(`^/[^/]+(/.*)$`),
		}},
	}
}

// rewrite는 값을 pattern의 첫 묶음으로 바꾼다.
func rewrite(pattern string) *matcherv3.RegexMatchAndSubstitute {
	return &matcherv3.RegexMatchAndSubstitute{Pattern: &matcherv3.RegexMatcher{Regex: pattern}, Substitution: `\1`}
}
