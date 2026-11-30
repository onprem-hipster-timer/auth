package extproc

import (
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
)

// NewGRPCServer는 s를 ext_proc 서비스로 등록한 gRPC 서버를 반환한다. 같은 서버는 표준 gRPC 상태 확인(grpc.health.v1)의
// 전체 서비스("") 요청에 SERVING으로 응답한다.
func NewGRPCServer(s *Server, opts ...grpc.ServerOption) *grpc.Server {
	server := grpc.NewServer(opts...)
	extprocv3.RegisterExternalProcessorServer(server, s)
	status := health.NewServer()
	status.SetServingStatus("", healthgrpc.HealthCheckResponse_SERVING)
	healthgrpc.RegisterHealthServer(server, status)
	return server
}
