//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesKratosHooks(t *testing.T) {
	startKratosPolicy(t)
	hooks := startHooks(t)
	handle := uniqueHandle("hook")
	guestID := newGuestIdentity(t, handle, "민수")

	var token string
	t.Run("게스트 로그인은 Authorization 헤더와 identity_id, schema_id 본문으로 /hooks/login을 호출한다", func(t *testing.T) {
		token = guestLogin(t, handle)
		got := hooks.take()
		require.Len(t, got, 1, "훅 요청")
		require.Equal(t, "/hooks/login", got[0].path, "훅 요청 %+v", got)
		require.Equal(t, "Bearer integration-hook-key", got[0].key, "훅 요청 %+v", got)
		require.Equal(t, guestID, got[0].body["identity_id"], "훅 요청 %+v", got)
		require.Equal(t, "guest", got[0].body["schema_id"], "훅 요청 %+v", got)
		require.Len(t, got[0].body, 2, "훅 요청 본문")
	})

	t.Run("게스트 세션의 이름 변경은 바뀐 traits로 /hooks/settings/profile을 호출하고 훅이 허용하면 저장된다", func(t *testing.T) {
		resp := rename(t, token, handle, "철수")
		got := hooks.take()
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
		require.Equal(t, 200, resp.status, "설정 응답 %s, 훅 요청 %+v", resp.body, got)
		require.Len(t, got, 1, "훅 요청")
		require.Equal(t, "/hooks/settings/profile", got[0].path, "훅 요청 %+v", got)
		require.Equal(t, "Bearer integration-hook-key", got[0].key, "훅 요청 %+v", got)
		require.Equal(t, guestID, got[0].body["identity_id"], "훅 요청 %+v", got)
		require.Equal(t, "guest", got[0].body["schema_id"], "훅 요청 %+v", got)
		require.Equal(t, "철수", got[0].body["traits"].(map[string]any)["name"], "훅 요청 %+v", got)
		require.Equal(t, handle, got[0].body["traits"].(map[string]any)["handle"], "훅 요청 %+v", got)
		require.Contains(t, whoami.body, `"name":"철수"`)
	})

	t.Run("훅이 거부한 이름 변경은 훅의 메시지 id로 거부되고 저장되지 않는다", func(t *testing.T) {
		resp := rename(t, token, handle, "거부")
		got := hooks.take()
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
		t.Logf("설정 응답 %d %s", resp.status, resp.body)
		require.NotEqual(t, 200, resp.status, "설정 응답 %s, 훅 요청 %+v", resp.body, got)
		require.Contains(t, resp.body, `"id":4000001`, "훅 요청 %+v", got)
		require.Len(t, got, 1, "훅 요청")
		require.Contains(t, whoami.body, `"name":"철수"`)
	})

	t.Run("회원의 로그인은 훅을 호출하지 않고, 이메일 인증 전 로그인은 계속 403 session_verified_address_required로 응답한다", func(t *testing.T) {
		email := newMember(t, password)
		loginToken(t, email)
		unverified := memberEmail()
		register(t, unverified, password)
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+unverified+`","password":"`+password+`"}`)
		verificationRequired(t, resp)
		require.Empty(t, hooks.take(), "훅 요청")
	})
}

func TestEnvoyWithKratosHooksDisabled(t *testing.T) {
	startKratosPolicy(t)
	hooks := startHooks(t)
	handle := uniqueHandle("nohook")
	newGuestIdentity(t, handle, "민수")

	t.Run("KRATOS_HOOK_URL을 설정하지 않으면 게스트 로그인과 이름 변경에 훅을 호출하지 않는다", func(t *testing.T) {
		token := guestLogin(t, handle)
		resp := rename(t, token, handle, "거부")
		require.Equal(t, 200, resp.status, "설정 응답 %s", resp.body)
		require.Empty(t, hooks.take(), "훅 요청")
	})
}
