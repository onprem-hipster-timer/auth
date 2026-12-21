package ready_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/onprem-hipster-timer/auth/internal/consent/internal/ready"
)

// closedAddress는 연결을 받지 않는 host:port다.
func closedAddress(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := lis.Addr().String()
	require.NoError(t, lis.Close())
	return address
}

func TestHTTP(t *testing.T) {
	var mu sync.Mutex
	var got []string
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, r.Method+" "+r.URL.RequestURI())
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	check := ready.HTTP(server.URL + "/health/ready")
	t.Run("GET 요청에 200으로 답하면 준비된 것이다", func(t *testing.T) {
		require.NoError(t, check(t.Context()))
		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, "GET /health/ready", got[len(got)-1])
	})
	for _, s := range []int{http.StatusServiceUnavailable, http.StatusInternalServerError, http.StatusNotFound, http.StatusNoContent} {
		t.Run(http.StatusText(s)+"로 답하면 준비되지 않은 것이다", func(t *testing.T) {
			mu.Lock()
			status = s
			mu.Unlock()
			t.Cleanup(func() {
				mu.Lock()
				status = http.StatusOK
				mu.Unlock()
			})
			require.ErrorIs(t, check(t.Context()), ready.ErrNotReady)
		})
	}
	t.Run("연결할 수 없으면 준비되지 않았다는 답과 다른 오류다", func(t *testing.T) {
		err := ready.HTTP("http://" + closedAddress(t) + "/health/ready")(t.Context())
		require.Error(t, err)
		require.NotErrorIs(t, err, ready.ErrNotReady)
	})
	t.Run("답하지 않으면 ctx가 끝날 때 돌아온다", func(t *testing.T) {
		hang := make(chan struct{})
		slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hang }))
		t.Cleanup(slow.Close)
		t.Cleanup(func() { close(hang) })
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		require.ErrorIs(t, ready.HTTP(slow.URL+"/health/ready")(ctx), context.DeadlineExceeded)
	})
}

func TestGRPC(t *testing.T) {
	var lc net.ListenConfig
	lis, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	status := health.NewServer()
	healthgrpc.RegisterHealthServer(server, status)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)
	check := ready.GRPC(lis.Addr().String())
	t.Run("전체 서비스가 SERVING이면 준비된 것이다", func(t *testing.T) {
		require.NoError(t, check(t.Context()))
	})
	t.Run("전체 서비스가 NOT_SERVING이면 준비되지 않은 것이다", func(t *testing.T) {
		status.SetServingStatus("", healthgrpc.HealthCheckResponse_NOT_SERVING)
		t.Cleanup(func() { status.SetServingStatus("", healthgrpc.HealthCheckResponse_SERVING) })
		require.ErrorIs(t, check(t.Context()), ready.ErrNotReady)
	})
	t.Run("연결할 수 없으면 준비되지 않았다는 답과 다른 오류다", func(t *testing.T) {
		err := ready.GRPC(closedAddress(t))(t.Context())
		require.Error(t, err)
		require.NotErrorIs(t, err, ready.ErrNotReady)
	})
}

func TestTCP(t *testing.T) {
	t.Run("연결을 받으면 준비된 것이다", func(t *testing.T) {
		var lc net.ListenConfig
		lis, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = lis.Close() })
		require.NoError(t, ready.TCP(lis.Addr().String())(t.Context()))
	})
	t.Run("연결할 수 없으면 오류다", func(t *testing.T) {
		require.Error(t, ready.TCP(closedAddress(t))(t.Context()))
	})
}

func TestLocal(t *testing.T) {
	for _, c := range []struct {
		hookClient, smokescreen bool
		want                    []string
	}{
		{false, false, []string{"policy", "kratos", "hydra"}},
		{true, false, []string{"policy", "hook-client", "kratos", "hydra"}},
		{false, true, []string{"policy", "smokescreen", "kratos", "hydra"}},
		{true, true, []string{"policy", "hook-client", "smokescreen", "kratos", "hydra"}},
	} {
		t.Run("켠 선택 대상만 확인한다: "+strings.Join(c.want, ", "), func(t *testing.T) {
			var got []string
			for _, target := range ready.Local(c.hookClient, c.smokescreen) {
				got = append(got, target.Name)
			}
			require.Equal(t, c.want, got)
		})
	}
	t.Run("연결할 수 없는 대상의 이유에는 주소와 포트가 없다", func(t *testing.T) {
		targets := []ready.Target{
			{Name: "http", Check: ready.HTTP("http://" + closedAddress(t) + "/health/ready")},
			{Name: "grpc", Check: ready.GRPC(closedAddress(t))},
			{Name: "tcp", Check: ready.TCP(closedAddress(t))},
		}
		w := get(t.Context(), ready.New(timeout, targets))
		require.Equal(t, http.StatusServiceUnavailable, w.Code)
		require.Equal(t, `{"errors":{"grpc":"연결할 수 없습니다.","http":"연결할 수 없습니다.","tcp":"연결할 수 없습니다."}}`,
			w.Body.String())
	})
}
