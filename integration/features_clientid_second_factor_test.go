//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// followEnvoy는 b로 address에서 시작해 Envoy 주소로 가는 3xx와 422 browser_location_change_required를 따라가고, Envoy 밖으로
// 가는 첫 주소를 돌려준다.
func followEnvoy(t *testing.T, b *browser, address string) string {
	t.Helper()
	for range 10 {
		if !strings.HasPrefix(address, envoyURL+"/") || strings.HasPrefix(address, envoyURL+"/?") {
			return address
		}
		address = redirected(t, b, address)
	}
	require.Fail(t, "리다이렉트가 끝나지 않음", "마지막 주소 %s", address)
	return ""
}

// metadataLogin은 b로 a의 인가 요청을 보내 identifier로 로그인하고(header를 붙인 비밀번호 제출, Kratos가 2단계 인증을 요구하면
// secret의 TOTP), 로그인 뒤 Envoy 밖으로 가는 첫 주소(인가 화면이나 redirect URI)를 돌려준다.
func (a metadataAuthorization) metadataLogin(t *testing.T, b *browser, identifier string, header http.Header, secret string) string {
	t.Helper()
	challenge := locationQuery(t, redirected(t, b, a.url())).Get("login_challenge")
	require.NotEmpty(t, challenge)
	resp := browserLogin(t, b, challenge, identifier, header)
	next := locationChange(t, resp)
	if strings.Contains(next, "aal=aal2") {
		require.NotEmpty(t, secret, "2단계 인증을 요구함: %s", next)
		query := next[strings.Index(next, "?")+1:]
		step := secondStep(t, b, query, turnstileHeader("challenge"), map[string]any{"method": "totp", "totp_code": totpCode(t, secret)})
		next = locationChange(t, step)
	}
	return followEnvoy(t, b, next)
}

func TestEnvoyWithFeaturesHydraClientIDMetadataSecondFactor(t *testing.T) {
	c := newMetadataClient(t, "second-factor.example.com", metadataCallback)
	startHooks(t)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	plainEmail, _ := newNamedMember(t, "회원")
	email, _ := newNamedMember(t, "2단계 회원")
	enrolled := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, enrolled, "", email, nil).status)
	secret := enrolTOTP(t, enrolled)

	t.Run("2단계 인증을 등록하지 않은 회원의 인가 요청은 인가 화면 없이 redirect URI로 access_denied를 받는다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		final := a.metadataLogin(t, newBrowser(t), plainEmail, nil, "")
		require.True(t, strings.HasPrefix(final, metadataCallback+"?"), "Location %q", final)
		require.Equal(t, "access_denied", locationQuery(t, final).Get("error"), "Location %q", final)
	})
	t.Run("게스트의 인가 요청은 인가 화면 없이 redirect URI로 access_denied를 받는다", func(t *testing.T) {
		handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
		newGuestIdentity(t, handle, "민수")
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		final := a.metadataLogin(t, newBrowser(t), handle, turnstileHeader("guest"), "")
		require.Equal(t, "access_denied", locationQuery(t, final).Get("error"), "Location %q", final)
	})
	var screen string
	b := newBrowser(t)
	t.Run("로그인 안에서 TOTP로 2단계 인증을 마친 회원은 인가 화면으로 가고 수락하면 토큰을 받는다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		screen = a.metadataLogin(t, b, email, nil, secret)
		require.True(t, strings.HasPrefix(screen, metadataScreen+"?consent_challenge="), "Location %q", screen)
		issued, _ := a.tokenScopes(t, a.decide(t, b, screen, false))
		require.Contains(t, issued, "mcp:read")
	})
	t.Run("수락한 consent_challenge를 다시 보내도 새 인가 코드를 받지 못한다", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{"consent_challenge": challengeOf(t, screen), "accept": true})
		resp := consentAPI(t, b, "POST", layout.ConsentPath, string(body))
		if resp.status == 200 {
			var out struct {
				RedirectTo string `json:"redirect_to"`
			}
			require.NoError(t, json.Unmarshal([]byte(resp.body), &out))
			again := b.do(t, "GET", out.RedirectTo, nil, "")
			require.NotContains(t, again.header.Get("Location"), "code=", "응답: %d %s", again.status, again.body)
		}
	})
	t.Run("다른 회원의 세션으로 인가 요청을 수락하면 403 consent_forbidden으로 답한다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		pending := a.metadataLogin(t, newBrowser(t), email, nil, secret)
		other := loggedIn(t, plainEmail)
		body, _ := json.Marshal(map[string]any{"consent_challenge": challengeOf(t, pending), "accept": true})
		resp := consentAPI(t, other, "POST", layout.ConsentPath, string(body))
		require.Equal(t, 403, resp.status, "응답: %s", resp.body)
		require.Contains(t, resp.body, `"consent_forbidden"`)
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataUnknownChallenge(t *testing.T) {
	c := newMetadataClient(t, "unknown-challenge.example.com", metadataCallback)
	startClientIDPolicy(t, c)
	email, _ := newNamedMember(t, "회원")
	b := loggedIn(t, email)

	t.Run("Hydra에 없는 consent_challenge로 인가 서비스에 바로 오면 인가 요청을 수락하지 않는다", func(t *testing.T) {
		resp := b.do(t, "GET", envoyURL+layout.ConsentPath+"?consent_challenge=unknown-challenge", nil, "")
		require.NotEqual(t, 303, resp.status, "응답: %d %s", resp.status, resp.body)
	})
	t.Run("Hydra에 없는 consent_verifier로 인가 엔드포인트에 오면 코드를 받지 못한다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		resp := b.do(t, "GET", a.url()+"&consent_verifier=unknown-verifier", nil, "")
		require.NotContains(t, resp.header.Get("Location"), "code=", "응답: %d %s", resp.status, resp.body)
	})
}

func TestEnvoyWithFeaturesHydraSecondFactorOtherClient(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	t.Run("URL client_id가 아닌 skip_consent 클라이언트는 2단계 인증을 등록하지 않은 회원도 코드를 받는다", func(t *testing.T) {
		auth := newAuthorization(t, true)
		other := newBrowser(t)
		memberEmail, _ := newNamedMember(t, "다른 회원")
		code := callback(t, other, redirected(t, other, auth.consentLocation(t, other, memberEmail, nil))).Get("code")
		require.NotEmpty(t, code)
	})
}
