//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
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
		require.Equal(t, 403, resp.status, "응답 %s, siteverify %q", resp.body, tokens)
		require.Contains(t, resp.body, `"guest_verification_failed"`)
		require.Len(t, tokens, 1, "siteverify")
		require.Equal(t, "reject-1", tokens[0], "siteverify")
		require.Equal(t, before, sessionCount(t, guestID), "세션 수")
	})

	var guestToken string
	t.Run("관리 API로 만든 게스트 identity는 통과하는 X-Turnstile-Token을 붙여 handle로 로그인하면 세션 토큰을 받고 세션이 하나 생긴다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-1"}}, guestLogin)
		guestToken = sessionToken(resp.body)
		tokens := turnstile.take()
		require.Equal(t, 200, resp.status, "응답 %s, siteverify %q", resp.body, tokens)
		require.NotEmpty(t, guestToken, resp.body)
		require.Len(t, tokens, 1, "siteverify")
		require.Equal(t, "accept-1", tokens[0], "siteverify")
		require.Equal(t, 1, sessionCount(t, guestID), "세션 수")
	})

	t.Run("게스트 세션의 이름 변경은 통과하는 X-Turnstile-Token을 붙이면 Kratos가 받아 whoami의 이름이 바뀐다", func(t *testing.T) {
		flow := newSettingsFlow(t, guestToken)
		body := `{"method":"profile","traits":{"handle":"` + handle + `","name":"철수"}}`
		refused := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {guestToken}}, body)
		require.Equal(t, 403, refused.status, "토큰 없는 설정 응답: %s", refused.body)
		require.Contains(t, refused.body, `"guest_verification_failed"`, "토큰 없는 설정 응답")
		changed := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {guestToken}, "X-Turnstile-Token": {"accept-2"}}, body)
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {guestToken}}, "")
		require.Equal(t, 200, changed.status, "설정 응답: %s, whoami: %s", changed.body, whoami.body)
		require.Contains(t, changed.body, `"state":"success"`, "설정 응답")
		require.Contains(t, whoami.body, `"name":"철수"`, "whoami")
		turnstile.take()
	})

	t.Run("게스트 규칙을 켜도 회원은 X-Turnstile-Token 없이 로그인하고 siteverify를 부르지 않는다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
		tokens := turnstile.take()
		require.Equal(t, 200, resp.status, "응답 %s, siteverify %q", resp.body, tokens)
		require.NotEmpty(t, sessionToken(resp.body), resp.body)
		require.Empty(t, tokens, "siteverify")
	})
}

func TestEnvoyWithKratosGuestHandle(t *testing.T) {
	_, turnstile := startKratosPolicy(t)
	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	newGuestIdentity(t, handle, "영희")
	guestLogin := `{"method":"password","identifier":"` + handle + `","password":"` + password + `"}`
	logged := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-" + handle}}, guestLogin)
	guestToken := sessionToken(logged.body)
	require.NotEmpty(t, guestToken, "게스트 로그인 응답: %d %s", logged.status, logged.body)

	for _, other := range []string{"changed-" + handle, "changed@example.com"} {
		t.Run("게스트 세션이 handle을 "+other+"로 변경하면 403 guest_handle_immutable로 거부하고 기존 handle로 계속 로그인한다", func(t *testing.T) {
			flow := newSettingsFlow(t, guestToken)
			resp := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {guestToken}, "X-Turnstile-Token": {"accept-handle-" + other}},
				`{"method":"profile","traits":{"handle":"`+other+`","name":"철수"}}`)
			whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {guestToken}}, "")
			login := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-login-" + other}}, guestLogin)
			turnstile.take()
			require.Equal(t, 403, resp.status, "설정 응답: %s, whoami: %s, 로그인 응답: %d %s", resp.body, whoami.body, login.status, login.body)
			require.Contains(t, resp.body, `"guest_handle_immutable"`, "설정 응답")
			require.Contains(t, whoami.body, `"handle":"`+handle+`"`, "whoami")
			require.Equal(t, 200, login.status, "로그인 응답: %s", login.body)
			require.NotEmpty(t, sessionToken(login.body), "로그인 응답: %s", login.body)
		})
	}

	t.Run("Kratos에 직접 보낸 게스트의 handle 변경은 게스트 도메인 주소가 아니면 Kratos가 400으로 거부한다", func(t *testing.T) {
		flow := newSettingsFlow(t, guestToken)
		req, err := http.NewRequestWithContext(t.Context(), "POST", "http://127.0.0.1:"+strconv.Itoa(layout.KratosPort)+"/self-service/settings?flow="+flow,
			strings.NewReader(`{"method":"profile","traits":{"handle":"changed@example.com","name":"철수"}}`))
		require.NoError(t, err)
		req.Header = http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json"}, "X-Session-Token": {guestToken}}
		resp, err := client.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {guestToken}}, "")
		require.Equal(t, 400, resp.StatusCode, "Kratos 응답, whoami: %s", whoami.body)
		require.Contains(t, whoami.body, `"handle":"`+handle+`"`, "whoami")
	})
}

func TestEnvoyWithKratosGuestAddress(t *testing.T) {
	startKratosPolicy(t)
	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	guestID := newGuestIdentity(t, handle, "영희")
	email := newMember(t, password)

	want := `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request","reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`
	for _, kind := range []string{"verification", "recovery"} {
		for _, address := range []string{handle, "unknown-" + handle} {
			t.Run(kind+" 플로우에 게스트 handle 도메인 주소 "+address+"를 제출하면 400 address_not_accepted로 응답한다", func(t *testing.T) {
				resp := submit(t, "/identity/self-service/"+kind+"?flow="+newFlow(t, kind), nil, `{"method":"code","email":"`+address+`"}`)
				require.Equal(t, 400, resp.status, resp.body)
				require.Equal(t, want, resp.body)
			})
		}
	}

	t.Run("거부한 요청 뒤에도 게스트 handle 주소로 보낸 메일이 없고 주소의 인증 상태는 completed로 유지된다", func(t *testing.T) {
		// 뒤에 요청한 회원의 복구 메일이 도착하면 앞의 요청도 발송 처리가 끝난 것이다
		sent := submit(t, "/identity/self-service/recovery?flow="+newFlow(t, "recovery"), nil, `{"method":"code","email":"`+email+`"}`)
		require.Equal(t, 200, sent.status, "회원 복구 응답: %s", sent.body)
		mailCode(t, email, recoveryMail, "", nil)
		for _, address := range []string{handle, "unknown-" + handle} {
			require.Equal(t, 0, mailCount(t, address), "%s로 보낸 메일 수", address)
		}
		require.Equal(t, "completed", addressStatus(t, guestID), "주소의 인증 상태")
	})
}
