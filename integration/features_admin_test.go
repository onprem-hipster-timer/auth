//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// testAdminOperations는 a로 허용한 네 요청이 Kratos 관리 API에서 처리되는지 검사한다.
func testAdminOperations(t *testing.T, a adminAccess) {
	var ids []string
	t.Run(a.name+"로 참조 애플리케이션의 본문으로 게스트 identity를 생성한다", func(t *testing.T) {
		for range 3 {
			ids = append(ids, a.createGuest(t, uniqueHandle("admin")))
		}
	})

	t.Run(a.name+"로 identity 목록을 2개씩 조회하고 Link의 다음 페이지 경로에 /identity를 붙여 다음 페이지를 조회한다", func(t *testing.T) {
		first := a.do(t, "GET", "/identity/admin/identities?page_size=2", "")
		next := nextLink(first.header)
		second := a.do(t, "GET", "/identity"+next, "")
		var page1, page2 []struct{ ID string }
		require.Equal(t, 200, first.status, "첫 페이지 %v, 다음 경로 %q, 다음 페이지 %d %s", first.header, next, second.status, second.body)
		require.True(t, strings.HasPrefix(next, "/admin/identities?"), "다음 경로 %q", next)
		require.Equal(t, 200, second.status, "다음 페이지 %s", second.body)
		require.NoError(t, json.Unmarshal([]byte(first.body), &page1), "첫 페이지 %s", first.body)
		require.NoError(t, json.Unmarshal([]byte(second.body), &page2), "다음 페이지 %s", second.body)
		require.Len(t, page1, 2, "첫 페이지")
		require.NotEmpty(t, page2, "다음 페이지")
		require.NotEqual(t, page1[0].ID, page2[0].ID, "첫 페이지와 다음 페이지의 첫 identity")
	})

	t.Run(a.name+"로 identity의 세션을 모두 만료한다", func(t *testing.T) {
		handle := uniqueHandle("session")
		id := a.createGuest(t, handle)
		login := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-" + handle}},
			`{"method":"password","identifier":"`+handle+`","password":"`+password+`"}`)
		require.Equal(t, 200, login.status, "게스트 로그인 응답: %s", login.body)
		require.Equal(t, 1, sessionCount(t, id), "세션 수")
		resp := a.do(t, "DELETE", "/identity/admin/identities/"+id+"/sessions", "")
		require.Equal(t, 204, resp.status, "세션 만료 응답: %+v", resp)
		require.Zero(t, sessionCount(t, id), "세션 만료 뒤 세션 수")
	})

	t.Run(a.name+"로 identity를 삭제한다", func(t *testing.T) {
		id := ids[len(ids)-1]
		resp := a.do(t, "DELETE", "/identity/admin/identities/"+id, "")
		require.Equal(t, 204, resp.status, "삭제 응답: %+v", resp)
		require.Equal(t, 404, identityStatus(t, id), "삭제 뒤 identity 조회 응답")
	})

	t.Run(a.name+"로 보낸 경로에 ..이 있어도 Envoy가 정규화한 경로가 허용한 경로이면 처리한다", func(t *testing.T) {
		resp := a.do(t, "DELETE", "/identity/admin/x/../identities/"+ids[0]+"/sessions", "")
		require.True(t, revoked(resp), "응답: %+v", resp)
	})
}

// refusedAdminRequests는 관리 경로가 Kratos·Hydra로 전달하지 않고 Envoy가 404로 응답해야 하는 요청이다. {id}는 있는
// identity의 id로 바꾼다.
var refusedAdminRequests = []struct{ method, path string }{
	{"PUT", "/identity/admin/identities/{id}"},
	{"PATCH", "/identity/admin/identities/{id}"},
	{"GET", "/identity/admin/identities/{id}"},
	{"GET", "/identity/admin/identities/{id}/sessions"},
	{"DELETE", "/identity/admin/identities"},
	{"PUT", "/identity/admin/identities"},
	{"DELETE", "/identity/admin/identities/{id}/credentials/password"},
	{"DELETE", "/identity/admin/identities/{id}/credentials/totp"},
	{"DELETE", "/identity/admin/identities/{id}/credentials/lookup_secret"},
	{"POST", "/identity/admin/recovery/code"},
	{"GET", "/identity/admin/sessions"},
	{"GET", "/identity/admin/courier/messages"},
	{"GET", "/identity/admin/Identities"},
	{"GET", "/identity/Admin/identities"},
	{"GET", "/identity/ADMIN/identities"},
	{"GET", "/identity/admin/identities/"},
	{"POST", "/identity/admin/identities/"},
	{"POST", "/identity/admin/identities?x=1"},
	{"DELETE", "/identity/admin/identities/{id}/"},
	{"DELETE", "/identity/admin/identities/{id}/extra"},
	{"DELETE", "/identity/admin/identities/{id}/sessions/"},
	{"GET", "/identity/admin/identities/{id}/../../sessions"},
	{"GET", "/identity/admin/keys/hydra.jwt.access-token"},
}

// escapedSlashAdminRequests는 관리 경로의 슬래시를 퍼센트 인코딩한 요청이다. 관리 리스너는 404, 공개 리스너는 400으로 응답한다.
var escapedSlashAdminRequests = []struct{ method, path string }{
	{"DELETE", "/identity/admin/identities%2F{id}"},
	{"DELETE", "/identity/admin/identities/{id}%2Fsessions"},
	{"DELETE", "/identity/admin/identities/{id}%2fcredentials%2fpassword"},
	{"DELETE", "/identity/admin/identities%5C{id}"},
	{"DELETE", "/identity/admin/identities%5c{id}"},
}

// testAdminRefusals는 a로 보낸 refusedAdminRequests가 본문 없는 404이고 identity가 그대로인지 검사한다. Kratos와 Hydra의 404는
// 본문이 있다.
func testAdminRefusals(t *testing.T, a adminAccess, extra []struct{ method, path string }) {
	id := a.createGuest(t, uniqueHandle("refused"))
	for _, r := range append(refusedAdminRequests, extra...) {
		path := strings.ReplaceAll(r.path, "{id}", id)
		t.Run(a.name+"로 보낸 "+r.method+" "+r.path+" 요청은 Envoy가 404로 응답한다", func(t *testing.T) {
			resp := a.do(t, r.method, path, `{}`)
			require.NoError(t, resp.err, "응답 %+v", resp)
			require.Equal(t, 404, resp.status, "응답 %+v", resp)
			require.Empty(t, resp.body)
			require.Equal(t, 200, identityStatus(t, id), "identity 조회 응답")
		})
	}
}

// testPublicAdminSlashes는 공개 리스너의 관리 경로 a가 퍼센트 인코딩한 슬래시가 있는 요청을 거절하고, 겹친 슬래시를 하나로 합친
// 경로로 처리하는지 검사한다.
func testPublicAdminSlashes(t *testing.T, a adminAccess) {
	id := a.createGuest(t, uniqueHandle("slashes"))
	for _, r := range escapedSlashAdminRequests {
		t.Run(a.name+"로 보낸 "+r.method+" "+r.path+" 요청은 Envoy가 본문 없는 400으로 응답한다", func(t *testing.T) {
			requireRefusedPath(t, a.do(t, r.method, strings.ReplaceAll(r.path, "{id}", id), ""))
			require.Equal(t, 200, identityStatus(t, id), "identity 조회 응답")
		})
	}
	t.Run(a.name+"로 보낸 경로에 겹친 슬래시가 있어도 합친 경로가 허용한 경로이면 처리한다", func(t *testing.T) {
		list := a.do(t, "GET", "/identity//admin//identities?page_size=1", "")
		require.Equal(t, 200, list.status, "목록 응답: %+v", list)
		deleted := a.do(t, "DELETE", "/identity/admin/identities//"+id, "")
		require.Equal(t, 204, deleted.status, "삭제 응답: %+v", deleted)
		require.Equal(t, 404, identityStatus(t, id), "삭제 뒤 identity 조회 응답")
	})
	t.Run("토큰 없이 보낸 /identity//admin/identities 요청은 Envoy가 401로 응답한다", func(t *testing.T) {
		resp := send(t, "GET", "/identity//admin/identities", http.Header{}, "")
		require.Equal(t, 401, resp.status, "응답 %+v", resp)
	})
}

func TestEnvoyWithFeaturesKratosAdminListener(t *testing.T) {
	startIssuer(t)
	startKratosPolicy(t)
	startHooks(t)
	listener := adminAccess{name: "관리 리스너", base: adminURL, header: http.Header{}}
	testAdminOperations(t, listener)
	testAdminRefusals(t, listener, escapedSlashAdminRequests)
	testAdminRefusals(t, listener, []struct{ method, path string }{
		{"GET", "/identity/admin//identities"},
		{"DELETE", "/identity/admin/identities//{id}"},
		{"GET", "/admin/identities"},
		{"GET", "/admin/keys/hydra.jwt.access-token"},
		{"GET", "/admin/clients"},
		{"PUT", "/admin/oauth2/auth/requests/login/accept"},
		{"PUT", "/admin/oauth2/auth/requests/consent/accept"},
		{"GET", "/consent"},
		{"POST", layout.RefreshHookPath},
		{"GET", "/identity/sessions/whoami"},
		{"GET", "/health/ready"},
	})
}

func TestEnvoyWithFeaturesKratosAdminToken(t *testing.T) {
	issuer := startIssuer(t)
	startKratosPolicy(t)
	startHooks(t)
	token := issuer.token(t, claims(nil))
	waitForJWKS(t, token)
	public := adminAccess{name: "공개 리스너의 관리 경로", base: envoyURL, header: bearer(token)}
	testAdminOperations(t, public)
	testAdminRefusals(t, public, nil)
	testPublicAdminSlashes(t, public)

	t.Run("sub가 batch인 토큰도 허용한다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/admin/identities?page_size=1", bearer(issuer.token(t, claims(map[string]any{"sub": "batch"}))), "")
		require.Equal(t, 200, resp.status, "응답 %s", resp.body)
	})

	other := newSigner(t, issuer.kid)
	for _, c := range []struct {
		name   string
		header http.Header
		status int
	}{
		{"토큰 없이", http.Header{}, 401},
		{"10분 전에 만료된 토큰으로", bearer(issuer.token(t, claims(map[string]any{"exp": time.Now().Add(-10 * time.Minute).Unix()}))), 401},
		{"다른 키로 서명한 토큰으로", bearer(other.token(t, claims(nil))), 401},
		{"iss가 다른 토큰으로", bearer(issuer.token(t, claims(map[string]any{"iss": "https://other.test"}))), 401},
		{"aud가 다른 토큰으로", bearer(issuer.token(t, claims(map[string]any{"aud": "other"}))), 403},
		{"sub가 허용 목록에 없는 토큰으로", bearer(issuer.token(t, claims(map[string]any{"sub": "someone"}))), 403},
	} {
		t.Run(c.name+" 보낸 identity 생성 요청은 Envoy가 "+strconv.Itoa(c.status)+"로 응답하고 identity를 생성하지 않는다", func(t *testing.T) {
			handle := uniqueHandle("token")
			header := c.header.Clone()
			header.Set("Content-Type", "application/json")
			resp := send(t, "POST", "/identity/admin/identities", header,
				`{"schema_id":"guest","traits":{"handle":"`+handle+`","name":"관리"}}`)
			var found []any
			getJSON(t, kratosAdmin+"/admin/identities?credentials_identifier="+handle, &found)
			require.Equal(t, c.status, resp.status, "응답 %s", resp.body)
			require.Empty(t, found, "생성된 identity")
		})
	}

	t.Run("유효한 토큰의 요청은 policy 서비스의 요청 제한에 집계하지 않는다", func(t *testing.T) {
		id := public.createGuest(t, uniqueHandle("limit"))
		for i := range 70 {
			resp := public.do(t, "DELETE", "/identity/admin/identities/"+id+"/sessions", "")
			require.True(t, revoked(resp), "%d번째 응답 %d %s", i+1, resp.status, resp.body)
		}
	})

	t.Run("공개 리스너의 /admin/clients는 유효한 토큰이 있어도 Hydra 공개 API가 404로 응답한다", func(t *testing.T) {
		resp := send(t, "GET", "/admin/clients", bearer(token), "")
		require.Equal(t, 404, resp.status, "응답 %s", resp.body)
		require.Contains(t, resp.body, "404 - Route not found")
	})
}
