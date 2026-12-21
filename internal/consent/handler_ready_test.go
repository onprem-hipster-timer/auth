package consent_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/ready"
)

// kratosReady는 Kratos 자리 대상 하나를 check로 확인하는 상태 확인 핸들러를 둔 인가 서비스를 띄우고 GET /health/ready를 보낸다.
func kratosReady(t *testing.T, check func(context.Context) error) result {
	t.Helper()
	s := consent.New("", consent.LocalUpstreams())
	s.Ready = ready.New(5*time.Second, []ready.Target{{Name: "kratos", Check: check}})
	service := httptest.NewServer(s.Handler())
	t.Cleanup(service.Close)
	return request(t, "GET", service.URL+"/health/ready", nil, "")
}

func TestReadyPath(t *testing.T) {
	t.Run("Ready가 있으면 GET /health/ready에 Ready로 답한다", func(t *testing.T) {
		resp := kratosReady(t, func(context.Context) error { return nil })
		require.Equal(t, result{200, "", `{"status":"ok"}`}, resp)
	})
	t.Run("Ready가 준비되지 않은 대상을 찾으면 503으로 답한다", func(t *testing.T) {
		resp := kratosReady(t, func(context.Context) error { return ready.ErrNotReady })
		require.Equal(t, result{503, "", `{"errors":{"kratos":"준비되지 않았습니다."}}`}, resp)
	})
}

func TestReadyFromEnv(t *testing.T) {
	for _, c := range []struct {
		hookURL, clientID, want string
	}{
		{"", "false", `{"errors":{"hydra":"` + timedOut + `","kratos":"` + timedOut + `","policy":"` + timedOut + `"}}`},
		{"http://app:8000/hooks", "false", `{"errors":{"hook-client":"` + timedOut + `","hydra":"` + timedOut + `",` +
			`"kratos":"` + timedOut + `","policy":"` + timedOut + `"}}`},
		{"", "true", `{"errors":{"hydra":"` + timedOut + `","kratos":"` + timedOut + `","policy":"` + timedOut + `",` +
			`"smokescreen":"` + timedOut + `"}}`},
	} {
		t.Run("KRATOS_HOOK_URL="+c.hookURL+", CLIENT_ID_METADATA_ENABLED="+c.clientID+"이면 켠 대상만 확인한다", func(t *testing.T) {
			// 시작하자마자 제한 시간이 지나 확인한 대상이 모두 제한 시간으로 적힌다
			t.Setenv("HEALTH_READY_TIMEOUT", "1ns")
			t.Setenv("KRATOS_HOOK_URL", c.hookURL)
			t.Setenv("CLIENT_ID_METADATA_ENABLED", c.clientID)
			h, err := consent.ReadyFromEnv()
			require.NoError(t, err)
			s := consent.New("", consent.LocalUpstreams())
			s.Ready = h
			service := httptest.NewServer(s.Handler())
			t.Cleanup(service.Close)
			require.Equal(t, result{503, "", c.want}, request(t, "GET", service.URL+"/health/ready?x=1", nil, ""))
		})
	}
	for name, value := range map[string]string{"HEALTH_READY_TIMEOUT": "0s", "CLIENT_ID_METADATA_ENABLED": "yes"} {
		t.Run(name+"를 읽을 수 없으면 이름을 적은 오류다", func(t *testing.T) {
			t.Setenv(name, value)
			_, err := consent.ReadyFromEnv()
			require.ErrorContains(t, err, name)
		})
	}
}

const timedOut = "제한 시간 안에 답하지 않았습니다."
