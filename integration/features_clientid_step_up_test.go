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

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// stepUpQuery는 screen(인가 화면 주소)으로 돌아오는 2단계 인증 로그인 플로우를 만드는 쿼리 문자열이다.
func stepUpQuery(screen string) string {
	return url.Values{"refresh": {"true"}, "aal": {"aal2"}, "return_to": {screen}}.Encode()
}

// describeStatus는 b의 세션으로 screen의 인가 요청 값을 읽은 응답이다.
func describeStatus(t *testing.T, b *browser, screen string) reply {
	t.Helper()
	return consentAPI(t, b, "GET", layout.ConsentPath+"/request?"+url.Values{"consent_challenge": {challengeOf(t, screen)}}.Encode(), "")
}

// acceptStatus는 b의 세션으로 screen의 인가 요청을 수락한 응답이다.
func acceptStatus(t *testing.T, b *browser, screen string) reply {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"consent_challenge": challengeOf(t, screen), "accept": true})
	return consentAPI(t, b, "POST", layout.ConsentPath, string(body))
}

// whoamiMethods는 b의 세션의 AAL과 인증 방법마다 마친 시각이다.
func whoamiMethods(t *testing.T, b *browser) string {
	t.Helper()
	resp := b.do(t, "GET", envoyURL+"/identity/sessions/whoami", http.Header{"Accept": {"application/json"}}, "")
	var s struct {
		AAL     string `json:"authenticator_assurance_level"`
		Methods []struct {
			Method      string `json:"method"`
			CompletedAt string `json:"completed_at"`
		} `json:"authentication_methods"`
	}
	_ = json.Unmarshal([]byte(resp.body), &s)
	out, _ := json.Marshal(s)
	return string(out)
}

func TestEnvoyWithFeaturesHydraClientIDMetadataStepUp(t *testing.T) {
	c := newMetadataClient(t, "step-up.example.com", metadataCallback)
	startHooks(t)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })

	t.Run("2단계 인증을 등록하지 않은 회원은 인가 화면에서 second_factor_required를 받고, 2단계 로그인 플로우에 TOTP와 복구 코드가 없으며, 설정 화면에서 TOTP를 등록한 같은 세션으로 수락하면 토큰을 받는다", func(t *testing.T) {
		email, _ := newNamedMember(t, "회원")
		b := newBrowser(t)
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		screen := a.metadataLogin(t, b, email, nil, "")
		require.True(t, strings.HasPrefix(screen, metadataScreen+"?consent_challenge="), "Location %q", screen)
		t.Logf("AAL1 세션: %s", whoamiMethods(t, b))
		for _, resp := range []reply{describeStatus(t, b, screen), acceptStatus(t, b, screen)} {
			require.Equal(t, 403, resp.status, "응답 %+v", resp)
			require.Contains(t, resp.body, `"second_factor_required"`)
		}
		flow := newBrowserFlow(t, b, "login", stepUpQuery(screen))
		require.Empty(t, inputNames(t, flow.raw.body, "totp"), "2단계 로그인 플로우: %s", flow.raw.body)
		require.Empty(t, inputNames(t, flow.raw.body, "lookup_secret"), "2단계 로그인 플로우: %s", flow.raw.body)
		enrolTOTP(t, b)
		t.Logf("TOTP 등록 뒤 세션: %s", whoamiMethods(t, b))
		require.Equal(t, 200, describeStatus(t, b, screen).status)
		issued, _ := a.tokenScopes(t, a.decide(t, b, screen, false))
		require.Contains(t, issued, "mcp:read")
	})

	t.Run("2단계 인증을 등록한 회원이 로그인 화면에서 비밀번호만 내면 Hydra로 가지 않고 2단계 로그인 플로우로 간다", func(t *testing.T) {
		email, _ := newNamedMember(t, "2단계 회원")
		setup := newBrowser(t)
		require.Equal(t, 200, browserLogin(t, setup, "", email, nil).status)
		enrolTOTP(t, setup)
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		b := newBrowser(t)
		challenge := locationQuery(t, redirected(t, b, a.url())).Get("login_challenge")
		next := locationChange(t, browserLogin(t, b, challenge, email, nil))
		require.Contains(t, next, "aal=aal2", "Location %q", next)
	})

	t.Run("인가 화면 주소를 return_to로 붙인 2단계 로그인을 마치면 그 주소로 돌아오고 인가 서비스는 방금 마친 2단계 인증으로 본다", func(t *testing.T) {
		email, _ := newNamedMember(t, "2단계 회원")
		setup := newBrowser(t)
		require.Equal(t, 200, browserLogin(t, setup, "", email, nil).status)
		secret := enrolTOTP(t, setup)
		b := newBrowser(t)
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		screen := a.metadataLogin(t, b, email, nil, secret)
		require.True(t, strings.HasPrefix(screen, metadataScreen+"?consent_challenge="), "Location %q", screen)
		before := whoamiMethods(t, b)
		f := newBrowserFlow(t, b, "login", stepUpQuery(screen))
		h := turnstileHeader("step-up")
		h.Set("Content-Type", "application/x-www-form-urlencoded")
		resp := b.do(t, "POST", f.Action, h, url.Values{"csrf_token": {f.CSRF}, "method": {"totp"}, "totp_code": {totpCode(t, secret)}}.Encode())
		t.Logf("2단계 인증 제출 전 세션 %s, 뒤 세션 %s", before, whoamiMethods(t, b))
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, screen, resp.header.Get("Location"))
		require.Equal(t, 200, describeStatus(t, b, screen).status)
		issued, _ := a.tokenScopes(t, a.decide(t, b, screen, false))
		require.Contains(t, issued, "mcp:read")
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataGuest(t *testing.T) {
	c := newMetadataClient(t, "guest.example.com", metadataCallback)
	startHooks(t)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	t.Run("게스트의 인가 요청은 인가 화면으로 가고, 거부하면 redirect URI로 access_denied를 받는다", func(t *testing.T) {
		handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
		newGuestIdentity(t, handle, "민수")
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		b := newBrowser(t)
		screen := a.metadataLogin(t, b, handle, turnstileHeader("guest"), "")
		require.True(t, strings.HasPrefix(screen, metadataScreen+"?consent_challenge="), "Location %q", screen)
		body, _ := json.Marshal(map[string]any{"consent_challenge": challengeOf(t, screen), "accept": false})
		resp := consentAPI(t, b, "POST", layout.ConsentPath, string(body))
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		var out struct {
			RedirectTo string `json:"redirect_to"`
		}
		require.NoError(t, json.Unmarshal([]byte(resp.body), &out))
		final := redirected(t, b, out.RedirectTo)
		require.Equal(t, "access_denied", locationQuery(t, final).Get("error"), "Location %q", final)
	})
}
