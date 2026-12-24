//go:build integration

package integration

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// testEnvDuration은 test.env에 적힌 name의 기간이다.
func testEnvDuration(t *testing.T, name string) time.Duration {
	t.Helper()
	data, err := os.ReadFile("test.env")
	require.NoError(t, err)
	for line := range strings.Lines(string(data)) {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), name+"="); ok {
			d, err := time.ParseDuration(value)
			require.NoError(t, err)
			return d
		}
	}
	require.Failf(t, "test.env에 값이 없음", "%s", name)
	return 0
}

// lifetime은 JWT token을 keys로 검증한 클레임의 exp - iat다.
func lifetime(t *testing.T, token string, keys []map[string]any) time.Duration {
	t.Helper()
	var claims struct {
		Exp int64 `json:"exp"`
		Iat int64 `json:"iat"`
	}
	require.NoError(t, verifyRS256(token, keys, &claims))
	return time.Duration(claims.Exp-claims.Iat) * time.Second
}

func TestEnvoyWithHydraTokenLifetime(t *testing.T) {
	startKratosPolicy(t)
	waitForHydra(t)
	_, keys := discovery(t)
	a := newAuthorization(t, true)
	email, _ := newNamedMember(t, "회원")
	t.Run("로그인으로 받은 ID 토큰의 exp - iat는 ACCESS_TOKEN_TTL이고 액세스 토큰은 그보다 1초까지 길다", func(t *testing.T) {
		want := testEnvDuration(t, "ACCESS_TOKEN_TTL")
		b := newBrowser(t)
		got := a.exchange(t, callback(t, b, redirected(t, b, a.consentLocation(t, b, email, nil))).Get("code"))
		access, id := lifetime(t, got.AccessToken, keys), lifetime(t, got.IDToken, keys)
		// Hydra는 액세스 토큰의 iat와 exp를 따로 계산해, 그 사이에 초가 바뀌면 exp - iat가 1초 길다
		require.Contains(t, []time.Duration{want, want + time.Second}, access, "액세스 토큰(ID 토큰 %v)과 ACCESS_TOKEN_TTL", id)
		require.Equal(t, want, id, "ID 토큰(액세스 토큰 %v)과 ACCESS_TOKEN_TTL", access)
	})
}

// assertScope는 액세스 토큰의 클레임 claims에서 scope가 granted(공백으로 이은 scope)이고 scp가 같은 scope의 목록인지 검사한다.
func assertScope(t *testing.T, claims map[string]any, granted string) {
	t.Helper()
	require.Equal(t, granted, claims["scope"], "클레임 %v", claims)
	scp := []any{}
	for _, scope := range strings.Fields(granted) {
		scp = append(scp, scope)
	}
	require.Equal(t, scp, claims["scp"], "클레임 %v", claims)
}

func TestEnvoyWithHydraTokenScope(t *testing.T) {
	startKratosPolicy(t)
	waitForHydra(t)
	_, keys := discovery(t)
	a := newAuthorization(t, true)
	email, _ := newNamedMember(t, "회원")
	t.Run("로그인으로 받은 액세스 토큰과 갱신한 액세스 토큰의 scope는 허용한 scope를 공백으로 이은 값이고 scp는 같은 목록이다", func(t *testing.T) {
		issued := a.exchange(t, a.code(t, email, nil))
		for _, token := range []string{issued.AccessToken, a.refreshed(t, issued.RefreshToken).AccessToken} {
			var claims map[string]any
			require.NoError(t, verifyRS256(token, keys, &claims))
			assertScope(t, claims, "openid offline_access")
		}
	})
}
