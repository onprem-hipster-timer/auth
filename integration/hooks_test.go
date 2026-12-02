//go:build integration

package integration

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestEnvoyWithFeaturesKratosHooks(t *testing.T) {
	startKratosPolicy(t)
	waitForHookToken(t)
	hooks := startHooks(t)
	handle := uniqueHandle("hook")
	guestID := newGuestIdentity(t, handle, "민수")

	var token string
	t.Run("게스트 로그인은 auth가 발급한 토큰과 identity_id, schema_id 본문으로 /hooks/login을 호출한다", func(t *testing.T) {
		token = guestLogin(t, handle)
		got := hooks.take()
		require.Len(t, got, 1, "훅 요청")
		require.Equal(t, "POST", got[0].method)
		require.Equal(t, "/hooks/login", got[0].path, "훅 요청 %+v", got)
		require.Equal(t, "127.0.0.1:9200", got[0].host, "훅 요청 %+v", got)
		require.Equal(t, guestID, got[0].body["identity_id"], "훅 요청 %+v", got)
		require.Equal(t, "guest", got[0].body["schema_id"], "훅 요청 %+v", got)
		require.Len(t, got[0].body, 2, "훅 요청 본문")
		c := requireHookToken(t, got[0])
		t.Logf("훅 요청 토큰의 클레임: %+v", c)
		require.InDelta(t, testEnvDuration(t, "ACCESS_TOKEN_TTL").Seconds(), float64(c.Exp-c.Iat), 1, "exp - iat")
	})

	t.Run("게스트 세션의 이름 변경은 같은 토큰과 바뀐 traits로 /hooks/settings/profile을 호출하고 훅이 허용하면 저장된다", func(t *testing.T) {
		resp := rename(t, token, handle, "철수")
		got := hooks.take()
		require.Equal(t, 200, resp.status, "설정 응답 %s, 훅 요청 %+v", resp.body, got)
		require.Len(t, got, 1, "훅 요청")
		require.Equal(t, "/hooks/settings/profile", got[0].path, "훅 요청 %+v", got)
		requireHookToken(t, got[0])
		require.Equal(t, guestID, got[0].body["identity_id"], "훅 요청 %+v", got)
		require.Equal(t, "guest", got[0].body["schema_id"], "훅 요청 %+v", got)
		require.Equal(t, "철수", got[0].body["traits"].(map[string]any)["name"], "훅 요청 %+v", got)
		require.Equal(t, handle, got[0].body["traits"].(map[string]any)["handle"], "훅 요청 %+v", got)
		require.Equal(t, "철수", currentName(t, token))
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

func TestEnvoyWithFeaturesKratosHookReplies(t *testing.T) {
	startKratosPolicy(t)
	waitForHookToken(t)
	hooks := startHooks(t)
	handle := uniqueHandle("hookreply")
	newGuestIdentity(t, handle, "민수")
	token := guestLogin(t, handle)
	hooks.take()
	const (
		refused = "훅의 메시지를 담은 플로우와 함께 400으로 거부된다"
		failed  = "error.code가 500인 오류와 함께 400으로 거부된다"
	)
	for _, c := range []struct {
		name, reply, result string
		status, calls       int
		body                []string
		saved               bool
	}{
		{"허용-204", "본문 없는 204", "저장된다", 200, 1, nil, true},
		{"거부", "403과 messages 본문", refused, 400, 1, []string{`"id":4000001`, "refused by hook"}, false},
		{"거부-400", "400과 messages 본문", refused, 400, 1, []string{`"id":4000001`, "refused by hook"}, false},
		{"거부-422", "422와 messages 본문", refused, 400, 1, []string{`"id":4000001`, "refused by hook"}, false},
		{"본문 없음", "본문 없는 200", failed, 400, 1, []string{`"code":500`}, false},
		{"JSON 아님", "JSON이 아닌 본문의 200", failed, 400, 1, []string{`"code":500`}, false},
		{"메시지 없는 거부", "messages가 없는 403", failed, 400, 1, []string{`"code":500`}, false},
		{"오류-500", "500", "훅을 세 번 호출한 뒤 훅 주소가 담긴 오류(error.code 500)와 함께 400으로 거부된다", 400, 3,
			[]string{`"code":500`, "POST http://127.0.0.1:8082/settings/profile giving up after 3 attempt(s)"}, false},
	} {
		t.Run("훅이 "+c.reply+"로 응답하면 이름 변경은 "+c.result, func(t *testing.T) {
			resp := rename(t, token, handle, c.name)
			got := hooks.take()
			require.Equal(t, c.status, resp.status, "설정 응답 %s", resp.body)
			for _, want := range c.body {
				require.Contains(t, resp.body, want)
			}
			require.Len(t, got, c.calls, "훅 요청")
			require.Equal(t, c.saved, currentName(t, token) == c.name, "저장된 이름")
		})
	}
	t.Run("훅이 10초 안에 응답하지 않으면 Kratos가 다시 호출하고 클라이언트는 요청 15초 뒤 Envoy의 504를 받는다", func(t *testing.T) {
		before := currentName(t, token)
		start := time.Now()
		resp := rename(t, token, handle, "느림")
		took := time.Since(start)
		got := hooks.take()
		require.Equal(t, 504, resp.status, "설정 응답 %s", resp.body)
		require.InDelta(t, layout.KratosResponseTimeout.Seconds(), took.Seconds(), 1)
		require.Len(t, got, 2, "훅 요청")
		require.InDelta(t, layout.KratosHookResponseTimeout.Seconds(), got[1].at.Sub(got[0].at).Seconds(), 1.5, "두 훅 요청 사이")
		require.Equal(t, before, currentName(t, token))
	})
}

func TestEnvoyWithFeaturesKratosHookLoginRefused(t *testing.T) {
	startKratosPolicy(t)
	waitForHookToken(t)
	hooks := startHooks(t)
	handle := uniqueHandle("hooklogin")
	id := newGuestIdentity(t, handle, "민수")
	hooks.replyToLogin(id, hookReplies["거부"])

	t.Run("훅이 거부한 게스트 로그인은 훅의 메시지를 담은 로그인 플로우로 400이 되고 세션을 발급하지 않는다", func(t *testing.T) {
		resp := guestLoginReply(t, handle)
		require.Equal(t, 400, resp.status, "로그인 응답 %s", resp.body)
		require.Contains(t, resp.body, `"id":4000001`)
		require.Empty(t, sessionToken(resp.body))
		require.Len(t, hooks.take(), 1, "훅 요청")
		require.Zero(t, sessionCount(t, id))
	})
}

func TestEnvoyWithFeaturesKratosHookUnreachable(t *testing.T) {
	startKratosPolicy(t)
	waitForHookToken(t)
	handle := uniqueHandle("hookdown")
	id := newGuestIdentity(t, handle, "민수")

	t.Run("애플리케이션에 연결할 수 없으면 게스트 로그인은 세 번 호출한 뒤 error.code 500인 오류로 400이 된다", func(t *testing.T) {
		resp := guestLoginReply(t, handle)
		require.Equal(t, 400, resp.status, "로그인 응답 %s", resp.body)
		require.Contains(t, resp.body, `"code":500`)
		require.Contains(t, resp.body, "POST http://127.0.0.1:8082/login giving up after 3 attempt(s)")
		require.Zero(t, sessionCount(t, id))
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
