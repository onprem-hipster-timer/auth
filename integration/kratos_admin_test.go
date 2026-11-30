//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithKratosAdminDisabled(t *testing.T) {
	startKratosPolicy(t)

	t.Run("관리 리스너를 켜지 않으면 관리 리스너 포트는 연결을 받지 않는다", func(t *testing.T) {
		resp := (adminAccess{name: "관리 리스너", base: adminURL, header: http.Header{}}).do(t, "GET", "/identity/admin/identities", "")
		require.Error(t, resp.err, "응답 %d", resp.status)
	})

	id := newGuestIdentity(t, uniqueHandle("disabled"), "관리")
	handle := uniqueHandle("disabled-create")
	for _, r := range []struct{ method, path, body string }{
		{"GET", "/identity/admin/identities", ""},
		{"POST", "/identity/admin/identities", `{"schema_id":"guest","traits":{"handle":"` + handle + `","name":"관리"}}`},
		{"DELETE", "/identity/admin/identities/{id}", ""},
		{"DELETE", "/identity/admin/identities/{id}/sessions", ""},
		{"GET", "/identity/admin/courier/messages", ""},
		{"GET", "/identity/Admin/identities", ""},
	} {
		t.Run("관리 경로 토큰을 설정하지 않으면 공개 리스너의 "+r.method+" "+r.path+" 요청은 Envoy가 404로 응답하고 Kratos로 전달하지 않는다", func(t *testing.T) {
			resp := send(t, r.method, strings.ReplaceAll(r.path, "{id}", id), http.Header{"Content-Type": {"application/json"}, "Authorization": {"Bearer x"}}, r.body)
			var found []any
			getJSON(t, kratosAdmin+"/admin/identities?credentials_identifier="+handle, &found)
			require.NoError(t, resp.err, "응답 %+v", resp)
			require.Equal(t, 404, resp.status, "응답 %+v", resp)
			require.Empty(t, resp.body)
			require.Empty(t, resp.header.Get("Location"))
			require.Empty(t, found, "생성된 identity")
			require.Equal(t, 200, identityStatus(t, id))
		})
	}

	t.Run("공개 리스너의 //admin/clients는 Hydra 공개 API가 정리한 경로(상대 주소)로 리다이렉트한다", func(t *testing.T) {
		resp := send(t, "GET", "//admin/clients", http.Header{}, "")
		require.Equal(t, 307, resp.status, "응답 헤더 %v", resp.header)
		require.Equal(t, "/admin/clients", resp.header.Get("Location"))
	})

	for _, r := range []struct{ method, path string }{
		{"GET", "/admin/clients"},
		{"GET", "/admin/oauth2/auth/requests/consent?consent_challenge=c"},
		{"PUT", "/admin/oauth2/auth/requests/consent/accept?consent_challenge=c"},
	} {
		t.Run("공개 리스너의 "+r.method+" "+r.path+"는 Hydra 공개 API가 404로 응답한다", func(t *testing.T) {
			resp := send(t, r.method, r.path, http.Header{}, "")
			require.Equal(t, 404, resp.status, resp.body)
			require.Contains(t, resp.body, "404 - Route not found")
		})
	}
}
