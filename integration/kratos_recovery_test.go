//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithKratosRecoveryFields(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	t.Run("복구 code 제출에 screen이 있으면 400 undefined_field로 답하고, 같은 플로우에 email을 보내면 코드를 보낸다", func(t *testing.T) {
		flow := newFlow(t, "recovery")
		refused := submit(t, "/identity/self-service/recovery?flow="+flow, nil, `{"method":"code","screen":"previous"}`)
		want := `{"error":{"id":"undefined_field","code":400,"status":"Bad Request","reason":"method가 받지 않는 필드입니다: screen"}}`
		require.Equal(t, 400, refused.status, "복구 응답: %s", refused.body)
		require.Equal(t, want, refused.body, "복구 응답")
		before := mailIDs(t, email, recoveryMail)
		sent := submit(t, "/identity/self-service/recovery?flow="+flow, nil, `{"method":"code","email":"`+email+`"}`)
		require.Equal(t, 200, sent.status, "복구 코드 요청 응답: %s", sent.body)
		require.Contains(t, sent.body, `"state":"sent_email"`, "복구 코드 요청 응답")
		require.NotEmpty(t, mailCode(t, email, recoveryMail, "", before), "복구 메일의 코드")
	})

	t.Run("email과 code로 하는 계정 복구는 세션과 설정 플로우를 받는다", func(t *testing.T) {
		token, settingsFlow := recoverySession(t, email)
		require.NotEmpty(t, token)
		require.NotEmpty(t, settingsFlow)
	})
}
