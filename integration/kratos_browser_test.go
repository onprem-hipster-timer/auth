//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// assertCookie는 resp의 Set-Cookie 중 이름이 prefix로 시작하는 쿠키가 Path=/, HttpOnly, Secure, SameSite=Lax인지 검사한다.
func assertCookie(t *testing.T, resp reply, prefix string) {
	t.Helper()
	for _, c := range resp.header.Values("Set-Cookie") {
		if !strings.HasPrefix(c, prefix) {
			continue
		}
		for _, attr := range []string{"; Path=/;", "; HttpOnly", "; Secure", "; SameSite=Lax"} {
			require.Contains(t, c, attr, "%s 쿠키", prefix)
		}
		return
	}
	require.Failf(t, "쿠키가 없음", "%s 쿠키, Set-Cookie %q", prefix, resp.header.Values("Set-Cookie"))
}

// browserIdentityID는 b의 쿠키로 Envoy를 거쳐 whoami를 요청한 세션의 identity id다.
func browserIdentityID(t *testing.T, b *browser) string {
	t.Helper()
	resp := b.do(t, "GET", envoyURL+"/identity/sessions/whoami", http.Header{"Accept": {"application/json"}}, "")
	var session struct {
		Identity struct{ ID string } `json:"identity"`
	}
	require.Equal(t, 200, resp.status, "whoami 응답: %s", resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &session), "whoami 응답: %s", resp.body)
	require.NotEmpty(t, session.Identity.ID, "whoami 응답: %s", resp.body)
	return session.Identity.ID
}

// consentChallenge는 b로 Hydra 주소 address에 요청하고, 승인 화면으로 이동하는 Location의 consent_challenge를 반환한다.
func consentChallenge(t *testing.T, b *browser, address string) string {
	t.Helper()
	resp := b.do(t, "GET", address, nil, "")
	u, err := url.Parse(resp.header.Get("Location"))
	require.Equal(t, 302, resp.status, "Location %q", resp.header.Get("Location"))
	require.NoError(t, err, "Location %q", resp.header.Get("Location"))
	require.NotEmpty(t, u.Query().Get("consent_challenge"), "Location %q", resp.header.Get("Location"))
	return u.Query().Get("consent_challenge")
}

func TestEnvoyWithHydraBrowserLogin(t *testing.T) {
	access, _ := startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	email := newMember(t, password)
	a := newAuthorization(t, true)
	b := newBrowser(t)

	var challenge string
	t.Run("공개 클라이언트의 인가 요청은 login_challenge를 붙인 Kratos 로그인 화면 주소로 이동한다", func(t *testing.T) {
		var location string
		location, challenge = a.loginChallenge(t, b)
		require.True(t, strings.HasPrefix(location, envoyURL+"/?login_challenge="), "Location %q", location)
	})

	var flow browserFlow
	t.Run("login_challenge로 만든 브라우저 로그인 플로우는 CSRF 쿠키를 설정하고, ui.action의 쿼리 문자열에는 flow만 있다", func(t *testing.T) {
		flow = newBrowserFlow(t, b, "login", url.Values{"login_challenge": {challenge}}.Encode())
		assertCookie(t, flow.raw, "csrf_token_")
		action, err := url.Parse(flow.Action)
		require.NoError(t, err, "ui.action %q", flow.Action)
		require.Equal(t, "/identity/self-service/login", action.Path, "ui.action %q", flow.Action)
		require.Equal(t, "flow="+flow.ID, action.RawQuery, "ui.action %q", flow.Action)
	})

	var next string
	t.Run("브라우저 로그인 제출에 Kratos는 세션 쿠키를 설정하고 422 browser_location_change_required로 Hydra 주소를 알리며, 세션의 identity로 접근 기록 한 줄이 남는다", func(t *testing.T) {
		access.take()
		resp := flow.submitJSON(t, b, http.Header{"X-Client-Ip": {"203.0.113.6"}},
			map[string]any{"method": "password", "identifier": email, "password": password})
		next = locationChange(t, resp)
		assertCookie(t, resp, "ory_kratos_session=")
		require.True(t, strings.HasPrefix(next, envoyURL+"/oauth2/auth?"), "redirect_browser_to %q", next)
		require.Contains(t, next, "login_verifier=", "redirect_browser_to")
		id := browserIdentityID(t, b)
		got := access.take()
		require.Len(t, got, 1, "접근 기록")
		require.Contains(t, got[0], `"event":"login","identity_id":"`+id+`","ip":"203.0.113.6"`, "접근 기록")
	})

	t.Run("Hydra 주소로 이동하면 승인 화면 주소로 다시 이동하고, 승인 요청의 subject는 로그인한 identity다", func(t *testing.T) {
		request := hydraRequest(t, "consent", consentChallenge(t, b, next))
		scope, _ := request["requested_scope"].([]any)
		audience, _ := request["requested_access_token_audience"].([]any)
		require.Equal(t, browserIdentityID(t, b), request["subject"], "승인 요청: %v", request)
		require.Contains(t, scope, "offline_access", "승인 요청: %v", request)
		require.Contains(t, audience, "app-api", "승인 요청: %v", request)
	})
}

func TestEnvoyWithHydraBrowserGuestLogin(t *testing.T) {
	_, turnstile := startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	guestID := newGuestIdentity(t, handle, "민수")
	a := newAuthorization(t, true)

	t.Run("통과하지 못하는 X-Turnstile-Token을 붙인 게스트 브라우저 로그인은 403 guest_verification_failed로 답하고 세션 쿠키와 Kratos 세션이 생기지 않는다", func(t *testing.T) {
		b := newBrowser(t)
		_, challenge := a.loginChallenge(t, b)
		resp := browserLogin(t, b, challenge, handle, http.Header{"X-Turnstile-Token": {"reject-browser"}})
		tokens := turnstile.take()
		require.Equal(t, 403, resp.status, "응답 %s, siteverify %q", resp.body, tokens)
		require.Contains(t, resp.body, `"guest_verification_failed"`)
		require.Len(t, tokens, 1, "siteverify")
		require.Equal(t, "reject-browser", tokens[0], "siteverify")
		require.Empty(t, b.cookie("ory_kratos_session"), "세션 쿠키")
		require.Equal(t, 0, sessionCount(t, guestID), "세션 수")
	})

	t.Run("통과하는 X-Turnstile-Token을 붙인 게스트 브라우저 로그인은 Hydra로 돌아가고, 승인 요청의 subject는 게스트 identity다", func(t *testing.T) {
		b := newBrowser(t)
		_, challenge := a.loginChallenge(t, b)
		resp := browserLogin(t, b, challenge, handle, http.Header{"X-Turnstile-Token": {"accept-browser"}})
		tokens := turnstile.take()
		require.Len(t, tokens, 1, "siteverify")
		require.Equal(t, "accept-browser", tokens[0], "siteverify")
		request := hydraRequest(t, "consent", consentChallenge(t, b, locationChange(t, resp)))
		require.Equal(t, guestID, request["subject"], "승인 요청: %v", request)
	})
}

// browserSettings는 b의 쿠키 세션으로 설정 브라우저 플로우를 만들고 fields를 header와 함께 제출한 응답이다.
func browserSettings(t *testing.T, b *browser, header http.Header, fields map[string]any) reply {
	t.Helper()
	return newBrowserFlow(t, b, "settings", "").submitJSON(t, b, header, fields)
}

func TestEnvoyWithKratosBrowserSettings(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	t.Run("비밀번호 로그인 쿠키 세션의 비밀번호 변경은 Kratos에 닿지 않고 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
		b := newBrowser(t)
		login := browserLogin(t, b, "", email, nil)
		require.Equal(t, 200, login.status, "로그인 응답: %s", login.body)
		resp := browserSettings(t, b, nil, map[string]any{"method": "password", "password": newPassword})
		require.Equal(t, 403, resp.status, "설정 응답: %s", resp.body)
		require.Contains(t, resp.body, `"settings_require_email_recovery"`, "설정 응답")
	})

	t.Run("브라우저 계정 복구로 만든 쿠키 세션은 비밀번호를 바꾸고, 바꾼 비밀번호로 로그인한다", func(t *testing.T) {
		b := newBrowser(t)
		flow := newBrowserFlow(t, b, "recovery", "")
		before := mailIDs(t, email, recoveryMail)
		sent := flow.submitJSON(t, b, nil, map[string]any{"method": "code", "email": email})
		require.Equal(t, 200, sent.status, "복구 코드 요청 응답: %s", sent.body)
		recovered := flow.submitJSON(t, b, nil, map[string]any{"method": "code", "code": mailCode(t, email, recoveryMail, "", before)})
		require.Equal(t, 200, recovered.status, "복구 코드 제출 응답: %s", recovered.body)
		require.Contains(t, recovered.body, `"action":"show_settings_ui"`, "복구 코드 제출 응답")
		assertCookie(t, recovered, "ory_kratos_session=")
		changed := browserSettings(t, b, nil, map[string]any{"method": "password", "password": newPassword})
		require.Equal(t, 200, changed.status, "설정 응답: %s", changed.body)
		require.Contains(t, changed.body, `"state":"success"`, "설정 응답")
		login := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
		require.Equal(t, 200, login.status, "바꾼 비밀번호 로그인 응답: %s", login.body)
		require.NotEmpty(t, sessionToken(login.body), "바꾼 비밀번호 로그인 응답: %s", login.body)
	})

}

func TestEnvoyWithKratosBrowserGuestSettings(t *testing.T) {
	_, turnstile := startKratosPolicy(t)
	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	newGuestIdentity(t, handle, "영희")
	guest := newBrowser(t)
	login := browserLogin(t, guest, "", handle, http.Header{"X-Turnstile-Token": {"accept-settings-login"}})
	require.Equal(t, 200, login.status, "게스트 로그인 응답: %s", login.body)
	turnstile.take()

	t.Run("게스트 쿠키 세션의 이름 변경은 X-Turnstile-Token이 없으면 403 guest_verification_failed, 통과하면 Kratos가 받아 이름이 바뀐다", func(t *testing.T) {
		rename := map[string]any{"method": "profile", "traits": map[string]any{"handle": handle, "name": "철수"}}
		refused := browserSettings(t, guest, nil, rename)
		changed := browserSettings(t, guest, http.Header{"X-Turnstile-Token": {"accept-settings-rename"}}, rename)
		whoami := guest.do(t, "GET", envoyURL+"/identity/sessions/whoami", nil, "")
		tokens := turnstile.take()
		require.Equal(t, 403, refused.status, "토큰 없는 응답 %s, 토큰 붙인 응답 %d %s, siteverify %q", refused.body, changed.status, changed.body, tokens)
		require.Contains(t, refused.body, `"guest_verification_failed"`, "토큰 없는 응답")
		require.Equal(t, 200, changed.status, "토큰 붙인 응답: %s", changed.body)
		require.Contains(t, whoami.body, `"name":"철수"`, "whoami")
		require.Len(t, tokens, 1, "siteverify")
	})

	t.Run("게스트 쿠키 세션이 handle을 바꾸면 403 guest_handle_immutable로 거부한다", func(t *testing.T) {
		resp := browserSettings(t, guest, http.Header{"X-Turnstile-Token": {"accept-settings-handle"}},
			map[string]any{"method": "profile", "traits": map[string]any{"handle": "changed-" + handle, "name": "철수"}})
		turnstile.take()
		require.Equal(t, 403, resp.status, resp.body)
		require.Contains(t, resp.body, `"guest_handle_immutable"`)
	})
}
