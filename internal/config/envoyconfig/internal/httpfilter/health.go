package httpfilter

import (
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

// Health는 :path가 layout.HealthPath인 요청에 넘기지 않고 직접 응답하는 필터다. 네 클러스터의 호스트가 모두
// 정상이면 200, 아니면 503이다.
func Health() *hcmv3.HttpFilter {
	all := &typev3.Percent{Value: 100}
	return typedconfig.Filter("envoy.filters.http.health_check", &healthcheckv3.HealthCheck{
		PassThroughMode: wrapperspb.Bool(false),
		Headers: []*routev3.HeaderMatcher{{
			Name: ":path",
			HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: &matcherv3.StringMatcher{
				MatchPattern: &matcherv3.StringMatcher_Exact{Exact: layout.HealthPath},
			}},
		}},
		ClusterMinHealthyPercentages: map[string]*typev3.Percent{
			cluster.KratosName: all, cluster.HydraName: all, cluster.PolicyName: all, cluster.ConsentName: all,
		},
	})
}
