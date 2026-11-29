//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/layout"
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

func TestEnvoyWithKratosGuestHandle(t *testing.T) {
	_, turnstile := startKratosPolicy(t)
	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	newGuestIdentity(t, handle, "영희")
	guestLogin := `{"method":"password","identifier":"` + handle + `","password":"` + password + `"}`
	logged := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-" + handle}}, guestLogin)
	guestToken := sessionToken(logged.body)
	if guestToken == "" {
		t.Fatalf("게스트 로그인 응답: %d %s", logged.status, logged.body)
	}

	for _, other := range []string{"changed-" + handle, "changed@example.com"} {
		t.Run("게스트 세션이 handle을 "+other+"로 변경하면 403 guest_handle_immutable로 거부하고 기존 handle로 계속 로그인한다", func(t *testing.T) {
			flow := newSettingsFlow(t, guestToken)
			resp := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {guestToken}, "X-Turnstile-Token": {"accept-handle-" + other}},
				`{"method":"profile","traits":{"handle":"`+other+`","name":"철수"}}`)
			whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {guestToken}}, "")
			login := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-login-" + other}}, guestLogin)
			turnstile.take()
			if resp.status != 403 || !strings.Contains(resp.body, `"guest_handle_immutable"`) || !strings.Contains(whoami.body, `"handle":"`+handle+`"`) ||
				login.status != 200 || sessionToken(login.body) == "" {
				t.Fatalf("설정 응답: %d %s, whoami: %s, 로그인 응답: %d %s", resp.status, resp.body, whoami.body, login.status, login.body)
			}
		})
	}

	t.Run("Kratos에 직접 보낸 게스트의 handle 변경은 게스트 도메인 주소가 아니면 Kratos가 400으로 거부한다", func(t *testing.T) {
		flow := newSettingsFlow(t, guestToken)
		req, err := http.NewRequestWithContext(t.Context(), "POST", "http://127.0.0.1:"+strconv.Itoa(layout.KratosPort)+"/self-service/settings?flow="+flow,
			strings.NewReader(`{"method":"profile","traits":{"handle":"changed@example.com","name":"철수"}}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header = http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json"}, "X-Session-Token": {guestToken}}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {guestToken}}, "")
		if resp.StatusCode != 400 || !strings.Contains(whoami.body, `"handle":"`+handle+`"`) {
			t.Fatalf("Kratos 응답 %d, whoami: %s", resp.StatusCode, whoami.body)
		}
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
				if resp.status != 400 || resp.body != want {
					t.Fatalf("응답: %d %s", resp.status, resp.body)
				}
			})
		}
	}

	t.Run("거부한 요청 뒤에도 게스트 handle 주소로 보낸 메일이 없고 주소의 인증 상태는 completed로 유지된다", func(t *testing.T) {
		// 뒤에 요청한 회원의 복구 메일이 도착하면 앞의 요청도 발송 처리가 끝난 것이다
		if sent := submit(t, "/identity/self-service/recovery?flow="+newFlow(t, "recovery"), nil, `{"method":"code","email":"`+email+`"}`); sent.status != 200 {
			t.Fatalf("회원 복구 응답: %d %s", sent.status, sent.body)
		}
		mailCode(t, email, recoveryMail, "", nil)
		for _, address := range []string{handle, "unknown-" + handle} {
			if n := mailCount(t, address); n != 0 {
				t.Fatalf("%s로 보낸 메일 %d개", address, n)
			}
		}
		if status := addressStatus(t, guestID); status != "completed" {
			t.Fatalf("주소의 인증 상태 %q", status)
		}
	})
}
