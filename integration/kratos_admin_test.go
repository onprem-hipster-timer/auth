//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
)

func TestEnvoyWithKratosAdminDisabled(t *testing.T) {
	startKratosPolicy(t)

	t.Run("관리 리스너를 켜지 않으면 관리 리스너 포트는 연결을 받지 않는다", func(t *testing.T) {
		if resp := (adminAccess{name: "관리 리스너", base: adminURL, header: http.Header{}}).do(t, "GET", "/identity/admin/identities", ""); resp.err == nil {
			t.Fatalf("응답 %d", resp.status)
		}
	})

	t.Run("관리 경로 토큰을 설정하지 않으면 공개 리스너의 /identity/admin/identities는 Kratos 공개 API가 관리 API 주소로 리다이렉트한다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/admin/identities", http.Header{"Authorization": {"Bearer x"}}, "")
		if resp.status != 307 || resp.header.Get("Location") != "https://127.0.0.1:4434/admin/identities" {
			t.Fatalf("응답 %d %v", resp.status, resp.header)
		}
	})

	t.Run("관리 경로 토큰을 설정하지 않으면 공개 리스너로 보낸 identity 생성 요청은 identity를 생성하지 않는다", func(t *testing.T) {
		handle := uniqueHandle("disabled")
		resp := send(t, "POST", "/identity/admin/identities", http.Header{"Content-Type": {"application/json"}},
			`{"schema_id":"guest","traits":{"handle":"`+handle+`","name":"관리"}}`)
		var found []any
		getJSON(t, kratosAdmin+"/admin/identities?credentials_identifier="+handle, &found)
		if resp.status == 201 || len(found) != 0 {
			t.Fatalf("응답 %d %s, 생성된 identity %d개", resp.status, resp.body, len(found))
		}
	})

	t.Run("공개 리스너의 /admin/clients는 Hydra 공개 API가 404로 응답한다", func(t *testing.T) {
		resp := send(t, "GET", "/admin/clients", http.Header{}, "")
		if resp.status != 404 || !strings.Contains(resp.body, "404 - Route not found") {
			t.Fatalf("응답 %d %s", resp.status, resp.body)
		}
	})
}
