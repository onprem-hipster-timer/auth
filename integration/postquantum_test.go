//go:build integration

package integration

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// readyWithin은 Kratos, Hydra가 마이그레이션을 마치고 준비될 때까지 기다리는 시간이다.
const readyWithin = 60 * time.Second

var hydraReady = "http://127.0.0.1:" + strconv.Itoa(layout.HydraAdminPort) + "/health/ready"

// ready는 address에 GET한 응답이 200이면 nil이다.
func ready(t *testing.T, address string) func() error {
	return func() error {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s 응답 %d", address, resp.StatusCode)
		}
		return nil
	}
}

func TestPostQuantumKeyExchange(t *testing.T) {
	if !t.Run("X25519만 제안하는 클라이언트는 PostgreSQL과 https 서버에 연결하지 못한다", func(t *testing.T) {
		for _, peer := range []mlkemPeer{postgresMLKEM, httpsMLKEM} {
			requireRejected(t, peer, []tls.CurveID{tls.X25519})
		}
	}) {
		t.FailNow()
	}

	t.Run("Kratos는 X25519MLKEM768만 받는 PostgreSQL에 연결해 준비된다", func(t *testing.T) {
		address := "http://127.0.0.1:" + strconv.Itoa(layout.KratosAdminPort) + "/admin/health/ready"
		requireConnects(t, "Kratos → PostgreSQL", readyWithin, ready(t, address))
	})

	t.Run("Hydra는 X25519MLKEM768만 받는 PostgreSQL에 연결해 준비된다", func(t *testing.T) {
		requireConnects(t, "Hydra → PostgreSQL", readyWithin, ready(t, hydraReady))
	})

	t.Run("Envoy 훅 리스너는 X25519MLKEM768만 받는 https 훅 주소로 요청을 전달한다", func(t *testing.T) {
		if err := ready(t, hydraReady)(); err != nil {
			t.Skipf("Hydra가 준비되지 않아 hook-client가 토큰을 받을 수 없음: %v", err)
		}
		// Envoy는 policy 서비스가 연결을 받은 뒤에 시작한다
		startHydraPolicy(t)
		startHookClient(t)
		requireConnects(t, "Envoy → 애플리케이션 훅(KRATOS_HOOK_URL)", 15*time.Second, func() error {
			status := hookListenerStatus(t, http.MethodPost, "/login", http.Header{"Content-Type": {"application/json"}})
			if status != http.StatusOK {
				return fmt.Errorf("훅 리스너 응답 %d", status)
			}
			return nil
		})
	})

	t.Run("policy 서비스의 HTTP 클라이언트는 X25519MLKEM768만 받는 https 서버에 연결한다", func(t *testing.T) {
		outboundClient := outbound.NewClient(3*time.Second, 5*time.Second)
		requireConnects(t, "policy 서비스 → https 서버", 15*time.Second, func() error {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+httpsMLKEM.address+"/", http.NoBody)
			if err != nil {
				return err
			}
			status, _, err := outbound.Fetch(outboundClient, req)
			if err != nil {
				return err
			}
			if status != http.StatusOK {
				return fmt.Errorf("응답 %d", status)
			}
			return nil
		})
	})
}
