//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesKratosSecondFactorEnrol(t *testing.T) {
	turnstile := startKratosPolicy(t)
	email, id := newNamedMember(t, "회원")
	b := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, b, "", email, nil).status)
	flow := newBrowserFlow(t, b, "settings", "")
	var secret string
	for _, n := range parseNodes(t, flow.raw.body).UI.Nodes {
		if n.Attributes.ID == "totp_secret_key" {
			secret = n.Attributes.Text.Text
		}
	}
	require.NotEmpty(t, secret, "설정 플로우: %s", flow.raw.body)
	body := func() map[string]any { return map[string]any{"method": "totp", "totp_code": totpCode(t, secret)} }

	t.Run("X-Turnstile-Token 없는 TOTP 등록은 403 verification_failed로 답하고 등록하지 않는다", func(t *testing.T) {
		resp := flow.submitJSON(t, b, nil, body())
		require.Equal(t, 403, resp.status, "응답: %s", resp.body)
		require.Contains(t, resp.body, `"verification_failed"`)
		require.NotContains(t, credentialTypes(t, id), "totp")
	})
	t.Run("통과하지 못하는 X-Turnstile-Token의 TOTP 등록은 403 verification_failed로 답하고 등록하지 않는다", func(t *testing.T) {
		resp := flow.submitJSON(t, b, http.Header{"X-Turnstile-Token": {"reject-enrol"}}, body())
		require.Equal(t, 403, resp.status, "응답: %s", resp.body)
		require.Contains(t, resp.body, `"verification_failed"`)
		require.NotContains(t, credentialTypes(t, id), "totp")
	})
	t.Run("통과하는 X-Turnstile-Token의 TOTP 등록은 Kratos가 받아 identity에 totp 자격 증명이 생긴다", func(t *testing.T) {
		turnstile.take()
		resp := flow.submitJSON(t, b, turnstileHeader("enrol"), body())
		require.Equal(t, 200, resp.status, "응답: %s", resp.body)
		require.Contains(t, credentialTypes(t, id), "totp")
		require.Len(t, turnstile.take(), 1, "siteverify")
	})
	t.Run("등록한 회원은 다른 브라우저에서 비밀번호로 로그인하면 aal=aal2 로그인으로 가고 whoami는 403 session_aal2_required다", func(t *testing.T) {
		other := newBrowser(t)
		next := locationChange(t, browserLogin(t, other, "", email, nil))
		require.Contains(t, next, "aal=aal2")
		whoami := other.do(t, "GET", envoyURL+"/identity/sessions/whoami", http.Header{"Accept": {"application/json"}}, "")
		require.Equal(t, 403, whoami.status, "whoami: %s", whoami.body)
		require.Contains(t, whoami.body, "session_aal2_required")
		require.Contains(t, inputNames(t, newBrowserFlow(t, other, "login", "aal=aal2").raw.body, "totp"), "totp_code")
	})
	t.Run("2단계 로그인의 TOTP 제출은 토큰이 없으면 403 verification_failed, 토큰이 통과하면 AAL2 세션이 된다", func(t *testing.T) {
		other := newBrowser(t)
		locationChange(t, browserLogin(t, other, "", email, nil))
		refused := secondStep(t, other, "aal=aal2", nil, body())
		require.Equal(t, 403, refused.status, "응답: %s", refused.body)
		require.Contains(t, refused.body, `"verification_failed"`)
		passed := secondStep(t, other, "aal=aal2", turnstileHeader("login"), body())
		require.Equal(t, 200, passed.status, "응답: %s", passed.body)
		require.Equal(t, "aal2", aal(t, passed.body))
	})
}

func TestEnvoyWithFeaturesKratosSecondFactorRecoveryCodes(t *testing.T) {
	startKratosPolicy(t)
	email, id := newNamedMember(t, "회원")
	b := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, b, "", email, nil).status)
	codes := enrolRecoveryCodes(t, b)
	require.Contains(t, credentialTypes(t, id), "lookup_secret")

	t.Run("복구 코드를 확정한 회원은 다른 브라우저에서 비밀번호 뒤 복구 코드로 AAL2 세션이 되고 쓴 코드는 다시 쓸 수 없다", func(t *testing.T) {
		other := newBrowser(t)
		locationChange(t, browserLogin(t, other, "", email, nil))
		require.Contains(t, inputNames(t, newBrowserFlow(t, other, "login", "aal=aal2").raw.body, "lookup_secret"), "lookup_secret")
		used := map[string]any{"method": "lookup_secret", "lookup_secret": codes[0]}
		passed := secondStep(t, other, "aal=aal2", turnstileHeader("lookup"), used)
		require.Equal(t, 200, passed.status, "응답: %s", passed.body)
		require.Equal(t, "aal2", aal(t, passed.body))
		again := newBrowser(t)
		locationChange(t, browserLogin(t, again, "", email, nil))
		refused := secondStep(t, again, "aal=aal2", turnstileHeader("reuse"), used)
		require.Equal(t, 400, refused.status, "응답: %s", refused.body)
	})
	t.Run("복구 코드 제출은 X-Turnstile-Token이 없으면 403 verification_failed로 답한다", func(t *testing.T) {
		other := newBrowser(t)
		locationChange(t, browserLogin(t, other, "", email, nil))
		refused := secondStep(t, other, "aal=aal2", nil, map[string]any{"method": "lookup_secret", "lookup_secret": codes[1]})
		require.Equal(t, 403, refused.status, "응답: %s", refused.body)
		require.Contains(t, refused.body, `"verification_failed"`)
	})
}

func TestEnvoyWithFeaturesKratosSecondFactorOwnership(t *testing.T) {
	startHooks(t)
	startKratosPolicy(t)
	victimEmail, victimID := newNamedMember(t, "회원")
	victim := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, victim, "", victimEmail, nil).status)
	enrolTOTP(t, victim)
	otherEmail, _ := newNamedMember(t, "다른 회원")
	other := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, other, "", otherEmail, nil).status)

	t.Run("다른 회원의 설정 플로우에 TOTP 해제를 제출해도 그 회원의 TOTP는 남는다", func(t *testing.T) {
		flow := newBrowserFlow(t, victim, "settings", "")
		resp := flow.submitJSON(t, other, turnstileHeader("unlink"), map[string]any{"method": "totp", "totp_unlink": true})
		require.NotEqual(t, 200, resp.status, "응답: %s", resp.body)
		require.Contains(t, credentialTypes(t, victimID), "totp")
	})
	t.Run("게스트 세션의 TOTP 등록 제출은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
		handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
		guestID := newGuestIdentity(t, handle, "민수")
		login := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), turnstileHeader("guest"),
			`{"method":"password","identifier":"`+handle+`","password":"`+password+`"}`)
		token := sessionToken(login.body)
		require.NotEmpty(t, token, "게스트 로그인: %s", login.body)
		header := turnstileHeader("guest-totp")
		header.Set("X-Session-Token", token)
		resp := submit(t, "/identity/self-service/settings?flow="+newSettingsFlow(t, token), header, `{"method":"totp","totp_code":"123456"}`)
		require.Equal(t, 403, resp.status, "응답: %s", resp.body)
		require.Contains(t, resp.body, `"settings_require_email_recovery"`)
		require.NotContains(t, credentialTypes(t, guestID), "totp")
	})
}
