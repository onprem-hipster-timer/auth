//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithKratosSecondFactorOff(t *testing.T) {
	startKratosPolicy(t)
	email, _ := newNamedMember(t, "회원")
	b := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, b, "", email, nil).status)

	t.Run("2단계 인증을 끄면 설정 플로우에 TOTP와 복구 코드 항목이 없다", func(t *testing.T) {
		flow := newBrowserFlow(t, b, "settings", "")
		require.Empty(t, inputNames(t, flow.raw.body, "totp"))
		require.Empty(t, inputNames(t, flow.raw.body, "lookup_secret"))
	})
	t.Run("2단계 인증을 끄면 TOTP 설정 제출은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
		flow := newBrowserFlow(t, b, "settings", "")
		resp := flow.submitJSON(t, b, turnstileHeader("off"), map[string]any{"method": "totp", "totp_code": "123456"})
		require.Equal(t, 403, resp.status, "응답: %s", resp.body)
		require.Contains(t, resp.body, `"settings_require_email_recovery"`)
	})
	t.Run("2단계 인증을 끄면 TOTP 로그인 제출은 X-Turnstile-Token 없이 Kratos로 간다", func(t *testing.T) {
		anonymous := newBrowser(t)
		resp := newBrowserFlow(t, anonymous, "login", "").submitJSON(t, anonymous, http.Header{},
			map[string]any{"method": "totp", "totp_code": "123456"})
		require.NotContains(t, resp.body, "verification_failed")
		require.NotEqual(t, 403, resp.status, "응답: %s", resp.body)
	})
}
