//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEnvoyWithKratosGuest(t *testing.T) {
	_, turnstile := startKratosPolicy(t)
	email := newMember(t, newPassword)

	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	guestID := newGuestIdentity(t, handle, "민수")
	guestLogin := `{"method":"password","identifier":"` + handle + `","password":"` + password + `"}`

	t.Run("통과하지 못하는 X-Turnstile-Token을 붙인 게스트 handle 로그인은 403 guest_verification_failed로 답하고 Kratos에 세션이 생기지 않는다", func(t *testing.T) {
		before := sessionCount(t, guestID)
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"reject-1"}}, guestLogin)
		tokens := turnstile.take()
		if resp.status != 403 || !strings.Contains(resp.body, `"guest_verification_failed"`) || len(tokens) != 1 || tokens[0] != "reject-1" ||
			sessionCount(t, guestID) != before {
			t.Fatalf("응답 %d %s, siteverify %q", resp.status, resp.body, tokens)
		}
	})

	var guestToken string
	t.Run("관리 API로 만든 게스트 identity는 통과하는 X-Turnstile-Token을 붙여 handle로 로그인하면 세션 토큰을 받고 세션이 하나 생긴다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-1"}}, guestLogin)
		guestToken = sessionToken(resp.body)
		tokens := turnstile.take()
		if resp.status != 200 || guestToken == "" || len(tokens) != 1 || tokens[0] != "accept-1" || sessionCount(t, guestID) != 1 {
			t.Fatalf("응답 %d %s, siteverify %q, 세션 %d개", resp.status, resp.body, tokens, sessionCount(t, guestID))
		}
	})

	t.Run("게스트 세션의 이름 변경은 통과하는 X-Turnstile-Token을 붙이면 Kratos가 받아 whoami의 이름이 바뀐다", func(t *testing.T) {
		flow := newSettingsFlow(t, guestToken)
		body := `{"method":"profile","traits":{"handle":"` + handle + `","name":"철수"}}`
		refused := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {guestToken}}, body)
		if refused.status != 403 || !strings.Contains(refused.body, `"guest_verification_failed"`) {
			t.Fatalf("토큰 없는 설정 응답: %d %s", refused.status, refused.body)
		}
		changed := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {guestToken}, "X-Turnstile-Token": {"accept-2"}}, body)
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {guestToken}}, "")
		if changed.status != 200 || !strings.Contains(changed.body, `"state":"success"`) || !strings.Contains(whoami.body, `"name":"철수"`) {
			t.Fatalf("설정 응답: %d %s, whoami: %s", changed.status, changed.body, whoami.body)
		}
		turnstile.take()
	})

	t.Run("게스트 규칙을 켜도 회원은 X-Turnstile-Token 없이 로그인하고 siteverify를 부르지 않는다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
		if tokens := turnstile.take(); resp.status != 200 || sessionToken(resp.body) == "" || len(tokens) != 0 {
			t.Fatalf("응답 %d %s, siteverify %q", resp.status, resp.body, tokens)
		}
	})
}
