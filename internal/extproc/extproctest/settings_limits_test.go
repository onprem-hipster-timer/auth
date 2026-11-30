package extproctest

import (
	"strconv"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// newSettingsLimitStreams는 sessions로 답하는 whoami와 제출을 세는 Server를 띄우고, 그 Counter의 시계를 돌려준다.
func newSettingsLimitStreams(t *testing.T, sessions map[string]string) (func() extprocv3.ExternalProcessor_ProcessClient, *clock) {
	t.Helper()
	l, c := newTestLimiter()
	return newSettingsServer(t, &fakeWhoami{sessions: sessions}, l), c
}

func TestProcessSettingsLimit(t *testing.T) {
	t.Run("같은 identity의 설정 제출은 10번까지 넘기고 11번째는 한도 10의 429로 답하며 다른 identity는 넘긴다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"a": recoverySession, "b": `{"identity":{"id":"identity-2"},"authentication_methods":[{"method":"code_recovery"}]}`})
		for i := range 10 {
			resp := settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "a", passwordChange)
			require.NotNil(t, resp.GetRequestBody(), "%d번째를 거절함: %v", i+1, resp)
		}
		resp := settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "a", passwordChange)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "11번째: %v", resp)
		require.Equal(t, "10", rateLimitLimit(resp), "11번째: %v", resp)
		assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "b", passwordChange))
	})
	t.Run("토큰이 달라도 같은 identity면 함께 센다", func(t *testing.T) {
		sessions := map[string]string{}
		for i := range 11 {
			sessions["t"+strconv.Itoa(i)] = recoverySession
		}
		stream, _ := newSettingsLimitStreams(t, sessions)
		for i := range 10 {
			assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "t"+strconv.Itoa(i), passwordChange))
		}
		resp := settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "t10", passwordChange)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "11번째: %v", resp)
	})
	t.Run("identity id가 없는 세션의 설정 제출은 클라이언트 IP로 10번까지 센다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"st": `{"authentication_methods":[{"method":"code_recovery"}]}`})
		for range 10 {
			assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange))
		}
		resp := settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "11번째: %v", resp)
	})
}

func TestProcessSettingsLimitNotCounted(t *testing.T) {
	t.Run("한도에 닿은 identity도 60초가 지나면, 그리고 다른 메서드면 넘긴다", func(t *testing.T) {
		stream, c := newSettingsLimitStreams(t, map[string]string{"st": recoverySession})
		for range 10 {
			settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange)
		}
		assertPassed(t, settingsSubmit(t, stream(), "PUT", settingsPath, jsonType, "st", passwordChange))
		c.t = c.t.Add(policy.DefaultLimits.Window)
		assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange))
	})
	t.Run("세션 규칙으로 거절한 설정 제출은 세지 않아 70번 거절한 뒤에도 넘긴다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"st": recoverySession, "pw": passwordSession})
		for range 70 {
			assertForbidden(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "pw", passwordChange))
		}
		assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange))
	})
	t.Run("본문의 표현으로 거절한 설정 제출은 세지 않는다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"st": recoverySession})
		for range 70 {
			assertUnreadableBody(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", `{"method":"password","traits.name":"x"}`))
		}
		assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange))
	})
}
