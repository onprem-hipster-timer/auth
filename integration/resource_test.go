//go:build integration

package integration

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// mcpResource는 TestEnvoyWithHydraResource의 클라이언트에 audience로 등록하는 리소스 서버 주소다.
const mcpResource = "https://mcp.example.com/mcp"

// audienceOf는 keys로 검증한 액세스 토큰 token의 aud다.
func audienceOf(t *testing.T, token string, keys []map[string]any) []any {
	t.Helper()
	return claimList(t, token, keys, "aud")
}

// claimList는 keys로 검증한 JWT token의 목록 클레임 name이다.
func claimList(t *testing.T, token string, keys []map[string]any, name string) []any {
	t.Helper()
	var claims map[string]any
	require.NoError(t, verifyRS256(token, keys, &claims))
	list, _ := claims[name].([]any)
	return list
}

func TestEnvoyWithHydraResource(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys := discovery(t)
	a := newAuthorization(t, true)
	// newAuthorization의 클라이언트와 같고 audience에 mcpResource를 더 등록한 클라이언트
	a.clientID = newPublicClient(t, map[string]any{
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"},
		"redirect_uris": []string{hydraCallback}, "scope": "openid offline_access",
		"audience": []string{"app-api", mcpResource}, "skip_consent": true,
	})
	email, _ := newNamedMember(t, "회원")

	t.Run("resource만 보낸 인가 요청의 액세스 토큰은 aud가 그 resource이고, 갱신한 액세스 토큰도 같다", func(t *testing.T) {
		r := a
		r.audience, r.resource = "", []string{mcpResource}
		got := r.exchange(t, r.code(t, email, nil))
		require.Equal(t, []any{mcpResource}, audienceOf(t, got.AccessToken, keys))
		refreshed := r.refreshed(t, got.RefreshToken)
		require.Equal(t, []any{mcpResource}, audienceOf(t, refreshed.AccessToken, keys))
	})
	t.Run("audience만 보낸 인가 요청의 액세스 토큰은 aud가 그 audience다", func(t *testing.T) {
		got := a.exchange(t, a.code(t, email, nil))
		require.Equal(t, []any{"app-api"}, audienceOf(t, got.AccessToken, keys))
	})
	t.Run("audience와 resource를 함께 보낸 인가 요청의 액세스 토큰은 aud에 두 값이 있다", func(t *testing.T) {
		r := a
		r.resource = []string{mcpResource}
		got := r.exchange(t, r.code(t, email, nil))
		require.Equal(t, []any{"app-api", mcpResource}, audienceOf(t, got.AccessToken, keys))
	})
	t.Run("클라이언트에 등록되지 않은 resource를 보낸 인가 요청은 코드 없이 invalid_target 오류로 돌아온다", func(t *testing.T) {
		r := a
		r.audience, r.resource = "", []string{mcpResource + "/"}
		b := newBrowser(t)
		query := callback(t, b, redirected(t, b, r.consentLocation(t, b, email, nil)))
		require.Equal(t, "invalid_target", query.Get("error"), "쿼리 %v", query)
		require.Empty(t, query.Get("code"), "쿼리 %v", query)
	})
}
