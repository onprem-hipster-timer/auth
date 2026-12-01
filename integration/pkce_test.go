//go:build integration

package integration

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// callbackWith는 새 브라우저로 a의 인가 요청에서 code_challenge와 code_challenge_method를 challenge, method로 바꿔(빈 값이면
// 빼고) 보내고, identifier로 로그인한 뒤 redirect_uri로 이동하는 Location의 쿼리 문자열이다. a는 skip_consent 클라이언트여야 한다.
func (a authorization) callbackWith(t *testing.T, challenge, method, identifier string) url.Values {
	t.Helper()
	u, err := url.Parse(a.url())
	require.NoError(t, err)
	q := u.Query()
	for name, value := range map[string]string{"code_challenge": challenge, "code_challenge_method": method} {
		q.Del(name)
		if value != "" {
			q.Set(name, value)
		}
	}
	u.RawQuery = q.Encode()
	b := newBrowser(t)
	login, err := url.Parse(redirected(t, b, u.String()))
	require.NoError(t, err)
	require.NotEmpty(t, login.Query().Get("login_challenge"), "Location %q", login)
	consent := redirected(t, b, locationChange(t, browserLogin(t, b, login.Query().Get("login_challenge"), identifier, nil)))
	require.True(t, strings.HasPrefix(consent, envoyURL+layout.ConsentPath+"?consent_challenge="), "Location %q", consent)
	return callback(t, b, redirected(t, b, consent))
}

// assertAuthorizeRefused는 redirect_uri로 받은 query가 code 없이 error=invalid_request와 보낸 state를 담는지 검사한다.
func assertAuthorizeRefused(t *testing.T, query url.Values) {
	t.Helper()
	t.Logf("redirect_uri의 쿼리 %v", query)
	require.Equal(t, "invalid_request", query.Get("error"), "쿼리 %v", query)
	require.Equal(t, "state-12345678", query.Get("state"), "쿼리 %v", query)
	require.Empty(t, query.Get("code"), "쿼리 %v", query)
}

func TestEnvoyWithHydraPKCE(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	a := newAuthorization(t, true)
	email, _ := newNamedMember(t, "회원")

	t.Run("공개 클라이언트가 code_challenge 없이 인가를 요청하면 로그인 뒤 redirect_uri로 code 대신 invalid_request를 받는다", func(t *testing.T) {
		assertAuthorizeRefused(t, a.callbackWith(t, "", "", email))
	})

	t.Run("공개 클라이언트가 code_challenge_method plain으로 인가를 요청하면 로그인 뒤 redirect_uri로 code 대신 invalid_request를 받는다", func(t *testing.T) {
		assertAuthorizeRefused(t, a.callbackWith(t, a.verifier, "plain", email))
	})

	t.Run("공개 클라이언트가 S256 code_challenge로 인가를 요청하면 로그인 뒤 code_verifier로 토큰을 받는다", func(t *testing.T) {
		require.NotEmpty(t, a.exchange(t, a.code(t, email, nil)).AccessToken)
	})

	t.Run("비밀 값이 있는 클라이언트는 PKCE 없이 인가 코드로 토큰을 받는다", func(t *testing.T) {
		require.NotEmpty(t, authorizationCodeToken(t, "subject-1", map[string]any{}))
	})
}
