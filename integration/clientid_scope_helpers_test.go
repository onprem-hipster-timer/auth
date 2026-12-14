//go:build integration

package integration

import (
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// metadataScreen은 URL client_id 클라이언트의 scope 테스트가 쓰는 인가 화면 주소다.
const metadataScreen = "https://app.example.com/consent"

// consentChallenge는 b로 a의 인가 요청을 보내 subject의 로그인을 Hydra 관리 API로 수락한 뒤, 인가 서비스가 이동시키는 주소다.
func (a metadataAuthorization) consentChallenge(t *testing.T, b *browser, subject string) string {
	t.Helper()
	login := locationQuery(t, redirected(t, b, a.url())).Get("login_challenge")
	require.NotEmpty(t, login)
	accepted := hydraAccept(t, "login", login, `{"subject":"`+subject+`"}`)
	consent := redirected(t, b, accepted)
	require.True(t, strings.HasPrefix(consent, envoyURL+layout.ConsentPath+"?"), "Location %q", consent)
	return redirected(t, b, consent)
}

// decide는 b의 세션으로 인가 화면 주소 screen의 인가 요청을 write로 수락하고, 클라이언트의 redirect URI로 가는 인가 응답의 code다.
func (a metadataAuthorization) decide(t *testing.T, b *browser, screen string, write bool) string {
	t.Helper()
	return a.decideOptIn(t, b, screen, write, nil)
}

// decideOptIn은 decide에 선택 scope optIn을 켜서 수락한다.
func (a metadataAuthorization) decideOptIn(t *testing.T, b *browser, screen string, write bool, optIn []string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"consent_challenge": challengeOf(t, screen), "accept": true, "write": write, "opt_in": optIn,
	})
	resp := consentAPI(t, b, "POST", layout.ConsentPath, string(body))
	require.Equal(t, 200, resp.status, "결정 응답: %s", resp.body)
	var out struct {
		RedirectTo string `json:"redirect_to"`
	}
	require.NoError(t, json.Unmarshal([]byte(resp.body), &out))
	return codeOf(t, redirected(t, b, out.RedirectTo), a.redirectURI)
}

// tokenScopes는 a의 code를 토큰으로 바꾼 액세스 토큰의 scp와, 리프레시 토큰으로 갱신한 액세스 토큰의 scp다.
func (a metadataAuthorization) tokenScopes(t *testing.T, code string) (issued, refreshed []any) {
	t.Helper()
	return a.tokenClaim(t, code, "scp")
}

// tokenClaim은 a의 code를 토큰으로 바꾼 액세스 토큰과 리프레시 토큰으로 갱신한 액세스 토큰의 목록 클레임 name이다.
func (a metadataAuthorization) tokenClaim(t *testing.T, code, name string) (issued, refreshed []any) {
	t.Helper()
	first, second := a.tokenClaims(t, code)
	list := func(claims map[string]any) []any { v, _ := claims[name].([]any); return v }
	return list(first), list(second)
}

// tokenClaims는 a의 code를 토큰으로 바꾼 액세스 토큰과 리프레시 토큰으로 갱신한 액세스 토큰의 클레임이다. 서명은 토큰을 받은 뒤의
// discovery 문서가 게시한 키로 확인한다.
func (a metadataAuthorization) tokenClaims(t *testing.T, code string) (issued, refreshed map[string]any) {
	t.Helper()
	resp := tokenRequest(t, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.redirectURI},
		"client_id": {a.clientID}, "code_verifier": {a.verifier}, "resource": a.resources})
	require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
	var got tokens
	require.NoError(t, json.Unmarshal([]byte(resp.body), &got))
	require.NotEmpty(t, got.RefreshToken, "토큰 응답: %s", resp.body)
	require.Empty(t, got.IDToken, "토큰 응답: %s", resp.body)
	again := tokenRequest(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {got.RefreshToken}, "client_id": {a.clientID},
		"resource": a.resources})
	require.Equal(t, 200, again.status, "갱신 응답: %s", again.body)
	var renewed tokens
	require.NoError(t, json.Unmarshal([]byte(again.body), &renewed))
	_, keys := discovery(t)
	require.NoError(t, verifyRS256(got.AccessToken, keys, &issued))
	require.NoError(t, verifyRS256(renewed.AccessToken, keys, &refreshed))
	return issued, refreshed
}

// loggedIn은 email 회원으로 Kratos에 로그인하고 TOTP를 등록해 방금 2단계 인증을 마친 AAL2 세션의 브라우저다. 이미 TOTP를 등록한
// 회원이면 비밀번호 뒤 그 TOTP로 2단계 로그인을 한다.
func loggedIn(t *testing.T, email string) *browser {
	t.Helper()
	b := newBrowser(t)
	resp := browserLogin(t, b, "", email, nil)
	if secret, ok := totpSecrets.Load(email); ok {
		locationChange(t, resp)
		step := secondStep(t, b, "aal=aal2", turnstileHeader("login"), map[string]any{"method": "totp", "totp_code": totpCode(t, secret.(string))})
		require.Equal(t, 200, step.status, "2단계 로그인 응답: %s", step.body)
		return b
	}
	require.Equal(t, 200, resp.status, "로그인 응답: %s", resp.body)
	totpSecrets.Store(email, enrolTOTP(t, b))
	return b
}

// totpSecrets는 loggedIn이 TOTP를 등록한 회원의 이메일 → TOTP 비밀 값이다.
var totpSecrets sync.Map
