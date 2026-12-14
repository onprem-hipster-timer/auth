//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// subject는 a의 code를 토큰으로 바꿔 받은 ID 토큰을 keys로 검증한 sub다.
func (a authorization) subject(t *testing.T, code string, keys []map[string]any) string {
	t.Helper()
	var claims struct {
		Sub string `json:"sub"`
	}
	require.NoError(t, verifyRS256(a.exchange(t, code).IDToken, keys, &claims))
	return claims.Sub
}

func TestEnvoyWithHydraRelogin(t *testing.T) {
	keys, a := startLogoutHydra(t)
	fresh := a
	fresh.prompt = "login"

	t.Run("A가 ID 토큰으로 로그아웃한 브라우저에서 B가 로그인하면 로그인 화면을 한 번 거쳐 B의 토큰을 받는다", func(t *testing.T) {
		emailA, _ := newNamedMember(t, "회원")
		emailB, idB := newNamedMember(t, "회원")
		b := newBrowser(t)
		rounds, query := a.signIn(t, b, emailA)
		require.Equal(t, 1, rounds, "A의 로그인 횟수")
		logOut(t, b, a.exchange(t, query.Get("code")).IDToken)
		t.Logf("Kratos 세션이 끝나기까지 %s", waitKratosSignedOut(t, b))

		rounds, query = a.signIn(t, b, emailB)

		require.Equal(t, 1, rounds, "B의 로그인 횟수")
		require.Equal(t, idB, a.subject(t, query.Get("code"), keys))
	})

	// 브라우저는 A로 로그인한 뒤 Kratos에서만 로그아웃해 Hydra가 A를 계속 기억한다.
	for _, c := range []struct {
		name   string
		auth   authorization
		rounds int
	}{
		{"Hydra가 A를 기억하는 브라우저에서 prompt=login으로 인가 요청을 보내 B가 로그인하면 로그인 화면을 한 번 거쳐 B의 토큰을 받는다", fresh, 1},
		{"Hydra가 A를 기억하는 브라우저에서 prompt 없이 인가 요청을 보내 B가 로그인하면 Hydra가 인가 요청을 다시 시작해 로그인 화면을 두 번 거친 뒤 B의 토큰을 받는다", a, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			emailA, _ := newNamedMember(t, "회원")
			emailB, idB := newNamedMember(t, "회원")
			b := newBrowser(t)
			rounds, _ := a.signIn(t, b, emailA)
			require.Equal(t, 1, rounds, "A의 로그인 횟수")
			kratosLogout(t, b)
			require.Equal(t, 401, b.whoami(t), "Kratos 로그아웃 뒤 whoami")
			require.True(t, rememberedLogin(t, a, b), "Kratos 로그아웃 뒤 Hydra가 A를 잊음")

			rounds, query := c.auth.signIn(t, b, emailB)

			require.Equal(t, c.rounds, rounds, "B의 로그인 횟수")
			require.Equal(t, idB, c.auth.subject(t, query.Get("code"), keys))
		})
	}
}
