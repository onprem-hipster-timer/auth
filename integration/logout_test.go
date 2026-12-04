//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// signedOut는 로그아웃 테스트 클라이언트의 post_logout_redirect_uri다. 이 주소에서 응답하는 서버는 없고 Location만 읽는다.
const signedOut = "http://127.0.0.1:9/signed-out"

// newLogoutAuthorization은 newAuthorization(skip_consent)으로 만든 클라이언트에 Hydra 관리 API로 post_logout_redirect_uris를
// signedOut으로 더하고 그 클라이언트의 인가 요청을 준비한다.
func newLogoutAuthorization(t *testing.T) authorization {
	t.Helper()
	a := newAuthorization(t, true)
	patchClient(t, a.clientID, `[{"op":"add","path":"/post_logout_redirect_uris","value":["`+signedOut+`"]}]`)
	return a
}

// patchClient는 Hydra 관리 API로 클라이언트 id에 JSON Patch patch를 적용한다.
func patchClient(t *testing.T, id, patch string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "PATCH", hydraClients+"/"+id, strings.NewReader(patch))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode, "클라이언트 변경 응답")
}

// rememberedLogin은 b로 a의 인가 요청을 새로 보냈을 때 Hydra가 기억한 로그인 세션으로 로그인 화면을 건너뛸 수 있다고 답하는지(로그인 요청의
// skip)다.
func rememberedLogin(t *testing.T, a authorization, b *browser) bool {
	t.Helper()
	_, challenge := a.loginChallenge(t, b)
	skip, ok := hydraRequest(t, "login", challenge)["skip"].(bool)
	require.True(t, ok, "로그인 요청의 skip")
	return skip
}

// logoutURL은 Hydra의 로그아웃 엔드포인트 주소다. idToken이 비어 있으면 id_token_hint 없이 만든다.
func logoutURL(idToken string) string {
	if idToken == "" {
		return envoyURL + "/oauth2/sessions/logout"
	}
	return envoyURL + "/oauth2/sessions/logout?" + url.Values{
		"id_token_hint": {idToken}, "post_logout_redirect_uri": {signedOut}, "state": {"logout-state-1"},
	}.Encode()
}

// logOut은 b로 idToken의 로그아웃 엔드포인트에 가서 인가 서비스와 Hydra를 거쳐 signedOut으로 돌아오는지 검사하고, 거쳐 간 인가 서비스
// 주소(logout_challenge)를 반환한다.
func logOut(t *testing.T, b *browser, idToken string) string {
	t.Helper()
	atConsent := redirected(t, b, logoutURL(idToken))
	require.True(t, strings.HasPrefix(atConsent, envoyURL+layout.LogoutPath+"?logout_challenge="), "Location %q", atConsent)
	atHydra := redirected(t, b, atConsent)
	require.True(t, strings.HasPrefix(atHydra, envoyURL+"/oauth2/sessions/logout?logout_verifier="), "Location %q", atHydra)
	require.Equal(t, signedOut+"?state=logout-state-1", redirected(t, b, atHydra))
	return atConsent
}

func TestEnvoyWithHydraLogout(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys := discovery(t)
	a := newLogoutAuthorization(t)

	t.Run("ID 토큰으로 로그아웃하면 브라우저는 등록한 post_logout_redirect_uri로 돌아오고 다음 인가 요청에서 Hydra가 로그인 세션을 기억하지 않는다", func(t *testing.T) {
		email, _ := newNamedMember(t, "회원")
		b := newBrowser(t)
		got := a.exchange(t, callback(t, b, redirected(t, b, a.consentLocation(t, b, email, nil))).Get("code"))
		require.NotEmpty(t, got.IDToken, "ID 토큰")
		require.True(t, rememberedLogin(t, a, b), "로그아웃 전에는 Hydra가 로그인 세션을 기억함")

		atConsent := logOut(t, b, got.IDToken)

		require.False(t, rememberedLogin(t, a, b), "로그아웃 뒤에도 Hydra가 로그인 세션을 기억함")

		again := b.do(t, "GET", atConsent, nil, "")
		require.Equal(t, 410, again.status, "같은 logout_challenge 응답 %s", again.body)
		require.Contains(t, again.body, `"invalid_logout_challenge"`)
		require.Empty(t, again.header.Get("Location"))
	})

	t.Run("리프레시 토큰으로 두 번 갱신해 받은 ID 토큰은 처음 ID 토큰과 같은 sid를 담고, 그 ID 토큰으로 로그아웃하면 Hydra가 로그인 세션을 기억하지 않는다", func(t *testing.T) {
		email, id := newNamedMember(t, "회원")
		want := map[string]any{"schema_id": "default", "email": email, "email_verified": true, "name": "회원"}
		b := newBrowser(t)
		got := a.exchange(t, callback(t, b, redirected(t, b, a.consentLocation(t, b, email, nil))).Get("code"))
		sid := assertClaims(t, got.IDToken, keys, id, want)["sid"]
		require.NotEmpty(t, sid, "처음 ID 토큰의 sid")
		for i := range 2 {
			got = a.refreshed(t, got.RefreshToken)
			require.Equal(t, sid, assertClaims(t, got.IDToken, keys, id, want)["sid"], "%d번째 갱신으로 받은 ID 토큰의 sid", i+1)
		}
		require.True(t, rememberedLogin(t, a, b), "로그아웃 전에는 Hydra가 로그인 세션을 기억함")

		logOut(t, b, got.IDToken)

		require.False(t, rememberedLogin(t, a, b), "로그아웃 뒤에도 Hydra가 로그인 세션을 기억함")
	})

	t.Run("ID 토큰 없이 로그아웃 엔드포인트로 가면 인가 서비스가 400 id_token_hint_required로 응답하고 Hydra는 로그인 세션을 계속 기억한다", func(t *testing.T) {
		email, _ := newNamedMember(t, "회원")
		b := newBrowser(t)
		a.exchange(t, callback(t, b, redirected(t, b, a.consentLocation(t, b, email, nil))).Get("code"))

		atConsent := redirected(t, b, logoutURL(""))
		require.True(t, strings.HasPrefix(atConsent, envoyURL+layout.LogoutPath+"?logout_challenge="), "Location %q", atConsent)
		refused := b.do(t, "GET", atConsent, http.Header{}, "")
		require.Equal(t, 400, refused.status, "응답 %s", refused.body)
		require.Contains(t, refused.body, `"id_token_hint_required"`)
		require.Empty(t, refused.header.Get("Location"))

		require.True(t, rememberedLogin(t, a, b), "거부한 뒤 Hydra가 로그인 세션을 잊음")
	})
}
