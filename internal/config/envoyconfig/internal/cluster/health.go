package cluster

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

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
