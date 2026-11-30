//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestEnvoyWithKratosPasswordLogin(t *testing.T) {
	access, _ := startKratosPolicy(t)
	email := memberEmail()

	t.Run("API 플로우로 비밀번호 가입을 제출하면 세션 토큰 없이 이메일 인증 플로우를 받는다", func(t *testing.T) {
		register(t, email, password)
	})

	var verification string
	t.Run("이메일 인증 전의 비밀번호 로그인은 세션 토큰 없이 403 session_verified_address_required와 새 이메일 인증 플로우로 응답한다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
		verification = verificationRequired(t, resp)
	})

	t.Run("로그인 응답의 이메일 인증 플로우에 메일로 받은 코드를 Envoy로 제출하면 이메일 인증이 완료된다", func(t *testing.T) {
		verifyEmail(t, email, verification)
	})

	t.Run("Cookie가 붙은 API 플로우 로그인 제출은 Envoy가 Cookie를 전달해 Kratos가 400으로 답한다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"Cookie": {"a=1"}},
			`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
		require.Equal(t, 400, resp.status, "로그인 응답: %s", resp.body)
		require.Empty(t, sessionToken(resp.body), "로그인 응답: %s", resp.body)
	})

	var token string
	t.Run("API 플로우 비밀번호 로그인을 Envoy로 제출하면 세션 토큰을 받고, whoami의 identity id로 접근 기록 한 줄이 남는다", func(t *testing.T) {
		access.take()
		flow := newFlow(t, "login")
		resp := submit(t, "/identity/self-service/login?flow="+flow, http.Header{"X-Client-Ip": {"203.0.113.5"}},
			`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
		token = sessionToken(resp.body)
		require.Equal(t, 200, resp.status, "로그인 응답: %s", resp.body)
		require.NotEmpty(t, token, "로그인 응답: %s", resp.body)
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
		var session struct {
			Identity struct{ ID string }
		}
		require.NoError(t, whoami.err, "whoami 응답: %+v", whoami)
		require.Equal(t, 200, whoami.status, "whoami 응답: %+v", whoami)
		require.Contains(t, whoami.body, email, "whoami")
		require.NoError(t, json.Unmarshal([]byte(whoami.body), &session), "whoami 응답: %+v", whoami)
		require.NotEmpty(t, session.Identity.ID, "whoami 응답: %+v", whoami)
		got := access.take()
		t.Logf("접근 기록: %q", got)
		require.Len(t, got, 1, "접근 기록")
		require.Contains(t, got[0], `"event":"login","identity_id":"`+session.Identity.ID+`","ip":"203.0.113.5"`, "접근 기록")
	})
}

func TestEnvoyWithKratosPasswordChange(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)
	token := loginToken(t, email)

	t.Run("비밀번호 로그인 세션의 비밀번호 변경 제출은 Kratos에 닿지 않고 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
		flow := newSettingsFlow(t, token)
		resp := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {token}},
			`{"method":"password","password":"`+newPassword+`"}`)
		want := `{"error":{"id":"settings_require_email_recovery","code":403,"status":"Forbidden","reason":"비밀번호는 메일로 받은 코드로 본인 확인을 마친 뒤에만 바꿀 수 있습니다."}}`
		require.Equal(t, 403, resp.status, "설정 응답: %s", resp.body)
		require.Equal(t, want, resp.body, "설정 응답")
	})

	t.Run("Kratos courier가 SMTP로 보낸 복구 코드로 만든 세션은 비밀번호를 바꾸고, 바꾼 비밀번호로 로그인한다", func(t *testing.T) {
		recoveryToken, settingsFlow := recoverySession(t, email)
		changed := submit(t, "/identity/self-service/settings?flow="+settingsFlow,
			http.Header{"X-Session-Token": {recoveryToken}, "Authorization": {"Bearer " + token}},
			`{"method":"password","password":"`+newPassword+`"}`)
		require.Equal(t, 200, changed.status, "설정 응답: %s", changed.body)
		require.Contains(t, changed.body, `"state":"success"`, "설정 응답")
		login := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
		require.Equal(t, 200, login.status, "바꾼 비밀번호 로그인 응답: %s", login.body)
		require.NotEmpty(t, sessionToken(login.body), "바꾼 비밀번호 로그인 응답: %s", login.body)
	})

	t.Run("로그인 플로우의 ui.action은 접두사가 붙은 Envoy 주소이고, 그 주소로 제출하면 세션 토큰을 받는다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/self-service/login/api", http.Header{"Accept": {"application/json"}}, "")
		var flow struct {
			ID string
			UI struct{ Action string }
		}
		require.NoError(t, resp.err, "플로우: %+v", resp)
		require.NoError(t, json.Unmarshal([]byte(resp.body), &flow), "플로우: %+v", resp)
		require.Equal(t, envoyURL+"/identity/self-service/login?flow="+flow.ID, flow.UI.Action, "ui.action")
		login := submit(t, strings.TrimPrefix(flow.UI.Action, envoyURL), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
		require.Equal(t, 200, login.status, "로그인 응답: %s", login.body)
		require.NotEmpty(t, sessionToken(login.body), "로그인 응답: %s", login.body)
	})
}

func TestEnvoyWithKratosRefusals(t *testing.T) {
	startKratosPolicy(t)

	t.Run("ASCII 밖의 문자가 든 식별자로 로그인을 제출하면 Kratos에 닿지 않고 400 invalid_identifier로 답한다", func(t *testing.T) {
		flow := newFlow(t, "login")
		resp := submit(t, "/identity/self-service/login?flow="+flow, nil,
			`{"method":"password","identifier":"mémber@example.com","password":"`+password+`"}`)
		want := `{"error":{"id":"invalid_identifier","code":400,"status":"Bad Request","reason":"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}}`
		require.Equal(t, 400, resp.status, resp.body)
		require.Equal(t, want, resp.body)
	})

	t.Run("traits를 문자열로 보낸 가입 제출은 Kratos에 닿지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		flow := newFlow(t, "registration")
		resp := submit(t, "/identity/self-service/registration?flow="+flow, nil,
			`{"method":"password","traits":"{\"email\":\"other@example.com\"}","password":"`+password+`"}`)
		require.Equal(t, 400, resp.status, resp.body)
		require.Equal(t, unreadableBodyJSON, resp.body)
	})
}

func TestEnvoyWithKratosClientAddress(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	t.Run("클라이언트 주소 헤더를 붙여 로그인하면 세션 기기 정보에 Envoy가 연결한 주소가 기록되고 위치는 비어 있다", func(t *testing.T) {
		header := http.Header{"User-Agent": {"client-address-test"}}
		for i, name := range layout.ClientAddressHeaders {
			header.Set(name, "198.51.100."+strconv.Itoa(i+1))
		}
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), header,
			`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {sessionToken(resp.body)}}, "")
		var session struct {
			Devices []struct {
				IPAddress string `json:"ip_address"`
				Location  string `json:"location"`
				UserAgent string `json:"user_agent"`
			} `json:"devices"`
		}
		require.Equal(t, 200, resp.status, "로그인 응답: %s, whoami: %s", resp.body, whoami.body)
		require.NoError(t, json.Unmarshal([]byte(whoami.body), &session), "whoami: %s", whoami.body)
		require.Len(t, session.Devices, 1, "whoami: %s", whoami.body)
		d := session.Devices[0]
		require.True(t, strings.HasPrefix(d.IPAddress, "127.0.0.1:"), "기기 정보: %+v", d)
		require.Empty(t, d.Location, "기기 정보: %+v", d)
		require.Equal(t, "client-address-test", d.UserAgent, "기기 정보: %+v", d)
	})
}
