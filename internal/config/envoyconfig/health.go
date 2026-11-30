package envoyconfig

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	healthcheckv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/health_check/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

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
