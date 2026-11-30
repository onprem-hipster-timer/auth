package extproctest

import (
	"testing"

	"github.com/stretchr/testify/require"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

func TestNewGRPCServerHealth(t *testing.T) {
	t.Run("policy 서비스가 요청을 받는 중이면 전체 서비스의 상태 확인에 SERVING으로 응답한다", func(t *testing.T) {
		conn := dial(t, &extproc.Server{})
		resp, err := healthgrpc.NewHealthClient(conn).Check(t.Context(), &healthgrpc.HealthCheckRequest{})
		require.NoError(t, err)
		require.Equal(t, healthgrpc.HealthCheckResponse_SERVING, resp.GetStatus())
	})
}
