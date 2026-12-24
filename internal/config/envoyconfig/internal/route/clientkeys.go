package route

import (
	"net/http"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ClientKeysName은 키 리스너와 그 HTTP 통계, 경로 설정의 이름이다.
const ClientKeysName = "client_keys"

// ClientKeys는 키 리스너의 경로 설정이다. 경로의 첫 세그먼트가 소문자 호스트[:포트]인 GET 요청의 첫 세그먼트를 Host로 옮기고
// 나머지 경로와 쿼리를 그대로 전달한다. 그 밖의 요청에는 Envoy가 404로 응답한다. Hydra가 다른 주소로 다시 요청하지 않도록 응답의
// Location 헤더를 지운다.
func ClientKeys() *routev3.RouteConfiguration {
	return &routev3.RouteConfiguration{Name: ClientKeysName, VirtualHosts: []*routev3.VirtualHost{{
		Name: ClientKeysName, Domains: []string{"*"},
		RequestHeadersToRemove: []string{"x-forwarded-proto"}, ResponseHeadersToRemove: []string{"location"},
		Routes: []*routev3.Route{{
			Match: &routev3.RouteMatch{
				PathSpecifier: &routev3.RouteMatch_SafeRegex{
					SafeRegex: &matcherv3.RegexMatcher{Regex: `/[a-z0-9.-]+(:[0-9]+)?/.*`},
				},
				Headers: []*routev3.HeaderMatcher{{
					Name: ":method",
					HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: &matcherv3.StringMatcher{
						MatchPattern: &matcherv3.StringMatcher_Exact{Exact: http.MethodGet},
					}},
				}},
			},
			Action: &routev3.Route_Route{Route: &routev3.RouteAction{
				ClusterSpecifier:     &routev3.RouteAction_Cluster{Cluster: cluster.ClientKeysName},
				Timeout:              durationpb.New(layout.ClientKeysTimeout),
				HostRewriteSpecifier: &routev3.RouteAction_HostRewritePathRegex{HostRewritePathRegex: rewrite(`^/([^/]+)/.*$`)},
				RegexRewrite:         rewrite(`^/[^/]+(/.*)$`),
			}},
		}},
	}}}
}

// rewrite는 값을 pattern의 첫 묶음으로 바꾼다.
func rewrite(pattern string) *matcherv3.RegexMatchAndSubstitute {
	return &matcherv3.RegexMatchAndSubstitute{Pattern: &matcherv3.RegexMatcher{Regex: pattern}, Substitution: `\1`}
}
