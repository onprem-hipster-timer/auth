//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// setLifespans는 Hydra 관리 API로 클라이언트 id의 토큰 유효 시간을 body로 정한다.
func setLifespans(t *testing.T, id, body string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "PUT", hydraClients+"/"+id+"/lifespans", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode, "유효 시간 변경 응답")
}

// Hydra는 로그아웃을 마친 뒤 로그인 때 Kratos가 넘긴 Kratos 세션을 Kratos 관리 API로 끝낸다(urls.identity_provider.url).
// 이 호출은 로그아웃 응답과 따로 진행되므로 whoami가 401이 될 때까지 기다린다.
func TestEnvoyWithHydraLogoutKratosSession(t *testing.T) {
	_, a := startLogoutHydra(t)

	t.Run("리프레시 토큰으로 두 번 갱신해 받은 ID 토큰으로 로그아웃하면 Kratos 세션도 끝나 그 세션 쿠키의 whoami가 401이고, 폐기하지 않은 리프레시 토큰은 계속 갱신된다", func(t *testing.T) {
		email, _ := newNamedMember(t, "회원")
		b := newBrowser(t)
		_, query := a.signIn(t, b, email)
		got := a.exchange(t, query.Get("code"))
		for range 2 {
			got = a.refreshed(t, got.RefreshToken)
		}
		require.Equal(t, 200, b.whoami(t), "로그아웃 전 whoami")

		logOut(t, b, got.IDToken)

		t.Logf("Kratos 세션이 끝나기까지 %s", waitKratosSignedOut(t, b))
		require.False(t, rememberedLogin(t, a, b), "로그아웃 뒤에도 Hydra가 로그인 세션을 기억함")
		a.refreshed(t, got.RefreshToken)
	})

	t.Run("Kratos에서 먼저 로그아웃한 브라우저도 ID 토큰으로 로그아웃하면 post_logout_redirect_uri로 돌아오고 Hydra가 로그인 세션을 기억하지 않는다", func(t *testing.T) {
		email, _ := newNamedMember(t, "회원")
		b := newBrowser(t)
		_, query := a.signIn(t, b, email)
		idToken := a.exchange(t, query.Get("code")).IDToken
		kratosLogout(t, b)

		logOut(t, b, idToken)

		require.False(t, rememberedLogin(t, a, b), "로그아웃 뒤에도 Hydra가 로그인 세션을 기억함")
	})
}

// id_token_hint의 exp와 sid에 따른 로그아웃 결과.
func TestEnvoyWithHydraLogoutIDTokenHint(t *testing.T) {
	keys, _ := startLogoutHydra(t)

	t.Run("유효 시간이 지난 ID 토큰으로 로그아웃해도 브라우저는 post_logout_redirect_uri로 돌아오고 Kratos 세션도 끝난다", func(t *testing.T) {
		short := newLogoutAuthorization(t)
		setLifespans(t, short.clientID, `{"authorization_code_grant_id_token_lifespan":"1s"}`)
		email, _ := newNamedMember(t, "회원")
		b := newBrowser(t)
		_, query := short.signIn(t, b, email)
		idToken := short.exchange(t, query.Get("code")).IDToken
		var claims struct{ Iat, Exp int64 }
		require.NoError(t, verifyRS256(idToken, keys, &claims))
		require.Equal(t, int64(1), claims.Exp-claims.Iat, "ID 토큰의 exp - iat")
		time.Sleep(time.Until(time.Unix(claims.Exp+1, 0)))

		logOut(t, b, idToken)

		t.Logf("Kratos 세션이 끝나기까지 %s", waitKratosSignedOut(t, b))
		require.False(t, rememberedLogin(t, short, b), "로그아웃 뒤에도 Hydra가 로그인 세션을 기억함")
	})

	t.Run("sid가 없는 Hydra 서명 JWT를 id_token_hint로 보내면 Hydra가 오류 화면 주소로 보내고 로그인 세션과 Kratos 세션은 남는다", func(t *testing.T) {
		// userinfo_signed_response_alg가 RS256인 클라이언트의 userinfo 응답은 ID 토큰과 같은 키로 서명하고 sid를 담지 않는다
		signed := newLogoutAuthorization(t)
		patchClient(t, signed.clientID, `[{"op":"add","path":"/userinfo_signed_response_alg","value":"RS256"}]`)
		email, _ := newNamedMember(t, "회원")
		b := newBrowser(t)
		_, query := signed.signIn(t, b, email)
		bearer := http.Header{"Authorization": {"Bearer " + signed.exchange(t, query.Get("code")).AccessToken}}
		info := send(t, "GET", "/userinfo", bearer, "")
		require.Equal(t, 200, info.status, "userinfo 응답 %s", info.body)
		var claims map[string]any
		require.NoError(t, verifyRS256(info.body, keys, &claims))
		require.NotContains(t, claims, "sid")

		resp := b.do(t, "GET", logoutURL(info.body), nil, "")

		require.Equal(t, 302, resp.status, "응답 %s", resp.body)
		location, err := url.Parse(resp.header.Get("Location"))
		require.NoError(t, err)
		require.Equal(t, envoyURL+"/oauth2/fallbacks/error", location.Scheme+"://"+location.Host+location.Path)
		require.Equal(t, "invalid_request", location.Query().Get("error"))
		require.Contains(t, location.Query().Get("error_description"), "id_token_hint is missing sid claim")
		require.Equal(t, 200, b.whoami(t), "거부한 뒤 whoami")
		require.True(t, rememberedLogin(t, signed, b), "거부한 뒤 Hydra가 로그인 세션을 잊음")
	})
}
