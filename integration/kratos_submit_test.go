//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// submitForm은 폼 본문을 header와 함께 POST한다.
func submitForm(t *testing.T, path string, header http.Header, values url.Values) reply {
	t.Helper()
	if header == nil {
		header = http.Header{}
	}
	header.Set("Content-Type", "application/x-www-form-urlencoded")
	header.Set("Accept", "application/json")
	resp := send(t, "POST", path, header, values.Encode())
	require.NoError(t, resp.err)
	return resp
}

// verificationFlow는 가입 응답의 continue_with에 있는 이메일 인증 플로우 id다.
func verificationFlow(t *testing.T, resp reply) string {
	t.Helper()
	var result struct {
		ContinueWith []struct {
			Flow struct {
				ID string `json:"id"`
			} `json:"flow"`
		} `json:"continue_with"`
	}
	require.Equal(t, 200, resp.status, "가입 응답: %s", resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &result), "가입 응답: %s", resp.body)
	require.Len(t, result.ContinueWith, 1, "가입 응답: %s", resp.body)
	return result.ContinueWith[0].Flow.ID
}

// assertKratosFlowError는 resp가 policy의 거절이 아니라 Kratos가 플로우 본문(ui)으로 답한 400인지 검사한다.
func assertKratosFlowError(t *testing.T, resp reply) {
	t.Helper()
	var flow struct {
		UI *struct {
			Action string `json:"action"`
		} `json:"ui"`
	}
	require.Equal(t, 400, resp.status, "응답: %s", resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &flow), "응답: %s", resp.body)
	require.NotNil(t, flow.UI, "Kratos 플로우 본문이 아님: %s", resp.body)
}

func TestEnvoyWithKratosFormSubmits(t *testing.T) {
	startKratosPolicy(t)

	t.Run("폼으로 비밀번호 가입, 인증 코드, 비밀번호 로그인을 제출하면 Kratos가 받는다", func(t *testing.T) {
		email := memberEmail()
		reg := submitForm(t, "/identity/self-service/registration?flow="+newFlow(t, "registration"), nil,
			url.Values{"method": {"password"}, "password": {password}, "traits.email": {email}})
		flow := verificationFlow(t, reg)
		code := mailCode(t, email, verificationMail, "flow="+flow, nil)
		verified := submitForm(t, "/identity/self-service/verification?flow="+flow, nil, url.Values{"method": {"code"}, "code": {code}})
		require.Equal(t, 200, verified.status, "인증 응답: %s", verified.body)
		require.Contains(t, verified.body, `"state":"passed_challenge"`, "인증 응답")
		login := submitForm(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			url.Values{"method": {"password"}, "identifier": {email}, "password": {password}})
		require.Equal(t, 200, login.status, "로그인 응답: %s", login.body)
		require.NotEmpty(t, sessionToken(login.body), "로그인 응답: %s", login.body)
	})

	t.Run("폼으로 복구 코드를 요청하고, 복구 세션의 비밀번호 변경을 폼으로 제출하면 Kratos가 받는다", func(t *testing.T) {
		email := newMember(t, password)
		before := mailIDs(t, email, recoveryMail)
		sent := submitForm(t, "/identity/self-service/recovery?flow="+newFlow(t, "recovery"), nil, url.Values{"method": {"code"}, "email": {email}})
		require.Equal(t, 200, sent.status, "복구 코드 요청 응답: %s", sent.body)
		mailCode(t, email, recoveryMail, "", before)
		token, settings := recoverySession(t, email)
		changed := submitForm(t, "/identity/self-service/settings?flow="+settings, http.Header{"X-Session-Token": {token}},
			url.Values{"method": {"password"}, "password": {newPassword}})
		require.Equal(t, 200, changed.status, "설정 응답: %s", changed.body)
		require.Contains(t, changed.body, `"state":"success"`, "설정 응답")
	})

	t.Run("대소문자가 다른 키로 보낸 JSON 가입은 정의된 이름으로 바뀌어 Kratos가 받는다", func(t *testing.T) {
		email := memberEmail()
		reg := submit(t, "/identity/self-service/registration?flow="+newFlow(t, "registration"), nil,
			`{"Method":"password","TRAITS":{"email":"`+email+`"},"Password":"`+password+`"}`)
		verificationFlow(t, reg)
	})
}

func TestEnvoyWithKratosSubmitContent(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	for _, c := range []struct{ name, kind, body string }{
		{"password가 없는 JSON 로그인", "login", `{"method":"password","identifier":"` + email + `"}`},
		{"password가 빈 JSON 로그인", "login", `{"method":"password","identifier":"` + email + `","password":""}`},
		{"traits가 없는 JSON 가입", "registration", `{"method":"password","password":"` + password + `"}`},
	} {
		t.Run(c.name+" 제출은 policy가 아니라 Kratos가 400 플로우 본문으로 답한다", func(t *testing.T) {
			assertKratosFlowError(t, submit(t, "/identity/self-service/"+c.kind+"?flow="+newFlow(t, c.kind), nil, c.body))
		})
	}
	t.Run("traits.email이 빈 폼 가입 제출은 policy가 아니라 Kratos가 400 플로우 본문으로 답한다", func(t *testing.T) {
		assertKratosFlowError(t, submitForm(t, "/identity/self-service/registration?flow="+newFlow(t, "registration"), nil,
			url.Values{"method": {"password"}, "password": {password}, "traits.email": {""}}))
	})
	t.Run("password가 수인 JSON 로그인 제출은 Kratos에 닿지 않고 400 invalid_field_type으로 답한다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil, `{"method":"password","identifier":"`+email+`","password":1}`)
		require.Equal(t, 400, resp.status, resp.body)
		require.Equal(t, `{"error":{"id":"invalid_field_type","code":400,"status":"Bad Request",`+
			`"reason":"필드의 값 형식이 맞지 않습니다: password(문자열)"}}`, resp.body)
	})
}

func TestEnvoyWithKratosBrowserFormSubmits(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	t.Run("브라우저 로그인 플로우에 폼으로 비밀번호 로그인을 제출하면 Kratos가 받아 세션 쿠키를 준다", func(t *testing.T) {
		b := newBrowser(t)
		flow := newBrowserFlow(t, b, "login", "")
		resp := flow.submitForm(t, b, nil, url.Values{"method": {"password"}, "identifier": {email}, "password": {password}})
		require.Equal(t, 200, resp.status, "로그인 응답: %s", resp.body)
		assertCookie(t, resp, "ory_kratos_session=")
	})

	t.Run("브라우저 복구 플로우에 폼으로 코드를 요청하고 제출하면 Kratos가 받는다", func(t *testing.T) {
		b := newBrowser(t)
		flow := newBrowserFlow(t, b, "recovery", "")
		before := mailIDs(t, email, recoveryMail)
		sent := flow.submitForm(t, b, nil, url.Values{"method": {"code"}, "email": {email}})
		require.Equal(t, 200, sent.status, "복구 코드 요청 응답: %s", sent.body)
		recovered := flow.submitForm(t, b, nil, url.Values{"method": {"code"}, "code": {mailCode(t, email, recoveryMail, "", before)}})
		require.Equal(t, 200, recovered.status, "복구 코드 제출 응답: %s", recovered.body)
		require.Contains(t, recovered.body, `"action":"show_settings_ui"`, "복구 코드 제출 응답")
	})
}

func TestEnvoyWithKratosGuestFormProfile(t *testing.T) {
	_, turnstile := startKratosPolicy(t)
	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	newGuestIdentity(t, handle, "민수")
	logged := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-1"}},
		`{"method":"password","identifier":"`+handle+`","password":"`+password+`"}`)
	token := sessionToken(logged.body)
	require.NotEmpty(t, token, "게스트 로그인 응답: %d %s", logged.status, logged.body)

	t.Run("게스트 세션의 이름 변경을 폼으로 제출하면 Kratos가 받아 whoami의 이름이 바뀐다", func(t *testing.T) {
		changed := submitForm(t, "/identity/self-service/settings?flow="+newSettingsFlow(t, token),
			http.Header{"X-Session-Token": {token}, "X-Turnstile-Token": {"accept-2"}},
			url.Values{"method": {"profile"}, "traits.handle": {handle}, "traits.name": {"영수"}})
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
		require.Equal(t, 200, changed.status, "설정 응답: %s", changed.body)
		require.Contains(t, changed.body, `"state":"success"`, "설정 응답")
		require.Contains(t, whoami.body, `"name":"영수"`, "whoami")
		turnstile.take()
	})
}
