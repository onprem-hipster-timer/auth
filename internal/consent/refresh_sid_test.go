package consent_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// refreshedClaims는 identityJSON의 identity로 갱신할 때 담기는 현재 클레임이다.
const refreshedClaims = `{"email":"me@example.com","email_verified":true,"name":"나","schema_id":"default"`

// hookBodyWithExt는 갱신 전 ID 토큰의 추가 클레임(session.id_token.id_token_claims.ext)이 ext인 hookBody다.
func hookBodyWithExt(t *testing.T, ext string) string {
	t.Helper()
	old := `"ext":{"name":"옛 이름","email_verified":false}`
	body := hookBody("identity-1")
	require.Contains(t, body, old)
	return strings.Replace(body, old, `"ext":`+ext, 1)
}

// refreshWithExt는 갱신 전 ID 토큰의 추가 클레임이 ext인 갱신을 identityJSON의 identity로 요청하고 200 응답 본문을 반환한다.
func refreshWithExt(t *testing.T, ext string) string {
	t.Helper()
	server := httptest.NewServer(&fakeKratos{identities: map[string]string{"identity-1": identityJSON}})
	t.Cleanup(server.Close)
	resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBodyWithExt(t, ext))
	require.Equal(t, 200, resp.status, "응답 %+v", resp)
	return resp.body
}

func TestRefreshSID(t *testing.T) {
	t.Run("갱신 전 ID 토큰에 sid가 있으면 새 ID 토큰은 같은 sid와 현재 클레임을 담고 액세스 토큰에는 sid가 없다", func(t *testing.T) {
		got := refreshWithExt(t, `{"name":"옛 이름","sid":"login-session-1"}`)
		want := `{"session":{"access_token":` + refreshedClaims + `},"id_token":` + refreshedClaims + `,"sid":"login-session-1"}}}`
		require.Equal(t, want, got)
	})

	t.Run("갱신 전 ID 토큰에 sid가 없으면 새 ID 토큰에도 sid가 없다", func(t *testing.T) {
		for _, ext := range []string{`{}`, `null`, `{"name":"옛 이름"}`} {
			require.Equal(t, sessionJSON(refreshedClaims+`}`), refreshWithExt(t, ext), "ext %s", ext)
		}
	})

	t.Run("sid가 빈 문자열이거나 문자열이 아니면 새 ID 토큰에 옮기지 않는다", func(t *testing.T) {
		for _, sid := range []string{`""`, `null`, `1`, `true`, `["login-session-1"]`, `{"id":"login-session-1"}`} {
			require.Equal(t, sessionJSON(refreshedClaims+`}`), refreshWithExt(t, `{"sid":`+sid+`}`), "sid %s", sid)
		}
	})

	t.Run("갱신 전 ID 토큰의 다른 추가 클레임은 sid와 함께 있어도 새 토큰에 옮기지 않는다", func(t *testing.T) {
		got := refreshWithExt(t, `{"sid":"login-session-1","acr_note":"x","name":"옛 이름","email_verified":false}`)
		want := `{"session":{"access_token":` + refreshedClaims + `},"id_token":` + refreshedClaims + `,"sid":"login-session-1"}}}`
		require.Equal(t, want, got)
	})
}
