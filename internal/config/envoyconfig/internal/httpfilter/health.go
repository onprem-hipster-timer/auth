package httpfilter

import (
	"regexp"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	healthcheckv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/health_check/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// Health는 경로가 layout.AlivePath인 요청(쿼리 문자열은 상관없음)에 넘기지 않고 직접 응답하는 필터다. Kratos, Hydra, policy
// 서비스, 인가 서비스와 hookClient가 true이면 hook-client, smokescreen이 true이면 Smokescreen까지, 클러스터의 호스트가 모두
// 정상이면 200, 아니면 503이다.
func Health(hookClient, smokescreen bool) *hcmv3.HttpFilter {
	all := &typev3.Percent{Value: 100}
	clusters := map[string]*typev3.Percent{
		cluster.KratosName: all, cluster.HydraName: all, cluster.PolicyName: all, cluster.ConsentName: all,
	}
	if hookClient {
		clusters[cluster.HookClientName] = all
	}
	if smokescreen {
		clusters[cluster.SmokescreenName] = all
	}
	return typedconfig.Filter("envoy.filters.http.health_check", &healthcheckv3.HealthCheck{
		PassThroughMode: wrapperspb.Bool(false),
		Headers: []*routev3.HeaderMatcher{{
			Name: ":path",
			HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: &matcherv3.StringMatcher{
				MatchPattern: &matcherv3.StringMatcher_SafeRegex{SafeRegex: &matcherv3.RegexMatcher{
					Regex: regexp.QuoteMeta(layout.AlivePath) + `(\?.*)?`,
				}},
			}},
		}},
		ClusterMinHealthyPercentages: clusters,
	})
}
