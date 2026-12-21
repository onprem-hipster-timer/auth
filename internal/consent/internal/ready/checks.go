package ready

import (
	"context"
	"net"
	"net/http"
	"strconv"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// client는 확인이 끝나면 연결을 닫는다. 확인 사이에 연결을 남겨 두지 않는다.
var client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

// Local은 같은 네트워크 네임스페이스의 대상(internal/config/layout)이다. policy 서비스와, hookClient가 true이면 hook-client를
// gRPC 상태 확인으로, smokescreen이 true이면 Smokescreen을 연결로, Kratos와 Hydra를 공개 API의 GET layout.ReadyPath로
// 확인한다.
func Local(hookClient, smokescreen bool) []Target {
	address := func(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }
	targets := []Target{{Name: "policy", Check: GRPC(address(layout.PolicyHost, layout.PolicyPort))}}
	if hookClient {
		hook := GRPC(address(layout.HookClientHost, layout.HookClientPort))
		targets = append(targets, Target{Name: "hook-client", Check: hook})
	}
	if smokescreen {
		targets = append(targets, Target{Name: "smokescreen", Check: TCP(address(layout.ProxyHost, layout.ProxyPort))})
	}
	return append(targets,
		Target{Name: "kratos", Check: HTTP("http://" + address(layout.KratosHost, layout.KratosPort) + layout.ReadyPath)},
		Target{Name: "hydra", Check: HTTP("http://" + address(layout.HydraHost, layout.HydraPort) + layout.ReadyPath)},
	)
}

// HTTP는 GET url에 200으로 답하면 준비된 것으로 보는 확인이다.
func HTTP(url string) Check {
	return func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return ErrNotReady
		}
		return nil
	}
}

// GRPC는 address의 gRPC 상태 확인(grpc.health.v1, 전체 서비스)이 SERVING이면 준비된 것으로 보는 확인이다. 확인마다 새로
// 연결한다.
func GRPC(address string) Check {
	return func(ctx context.Context) error {
		conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return err
		}
		defer func() { _ = conn.Close() }()
		resp, err := healthgrpc.NewHealthClient(conn).Check(ctx, &healthgrpc.HealthCheckRequest{})
		if err != nil {
			return err
		}
		if resp.GetStatus() != healthgrpc.HealthCheckResponse_SERVING {
			return ErrNotReady
		}
		return nil
	}
}

// TCP는 address가 연결을 받으면 준비된 것으로 보는 확인이다. 연결한 뒤 아무것도 보내지 않고 닫는다.
func TCP(address string) Check {
	return func(ctx context.Context) error {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", address)
		if err != nil {
			return err
		}
		_ = conn.Close()
		return nil
	}
}
