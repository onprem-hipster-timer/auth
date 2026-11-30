//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// adminAccess는 관리 경로 하나다. base는 요청할 주소, header는 요청마다 붙이는 헤더다.
type adminAccess struct {
	name, base string
	header     http.Header
}

// adminURL은 관리 리스너의 주소다.
var adminURL = "http://127.0.0.1:" + strconv.Itoa(layout.AdminListenPort)

// do는 a로 method path 요청을 보낸다. 공개 리스너로 보내는 요청에는 send와 같이 ORIGIN_HEADER_NAME 헤더를 붙인다.
func (a adminAccess) do(t *testing.T, method, path, body string) reply {
	t.Helper()
	header := a.header.Clone()
	if body != "" {
		header.Set("Content-Type", "application/json")
	}
	if a.base == envoyURL {
		return send(t, method, path, header, body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, a.base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header
	resp, err := client.Do(req)
	if err != nil {
		return reply{err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	return reply{resp.StatusCode, resp.Header.Get("Content-Type"), string(data), resp.Header, err}
}

// createGuest는 a로 참조 애플리케이션과 같은 본문의 게스트 identity를 만들고 그 id를 반환한다.
func (a adminAccess) createGuest(t *testing.T, handle string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"schema_id":            "guest",
		"traits":               map[string]any{"handle": handle, "name": "관리"},
		"state":                "active",
		"credentials":          map[string]any{"password": map[string]any{"config": map[string]any{"password": password}}},
		"verifiable_addresses": []any{map[string]any{"value": handle, "via": "email", "verified": true, "status": "completed"}},
	})
	resp := a.do(t, "POST", "/identity/admin/identities", string(body))
	var identity struct{ ID string }
	if resp.err != nil || resp.status != 201 || json.Unmarshal([]byte(resp.body), &identity) != nil || identity.ID == "" {
		t.Fatalf("생성 응답: %+v", resp)
	}
	return identity.ID
}

// identityStatus는 Kratos 관리 API에 직접 요청한 identity 조회의 응답 상태다.
func identityStatus(t *testing.T, id string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", kratosAdmin+"/admin/identities/"+id+"?include_credential=password", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// nextLink는 Link 헤더의 rel="next" 주소다.
func nextLink(header http.Header) string {
	m := regexp.MustCompile(`<([^>]*)>;\s*rel="next"`).FindStringSubmatch(header.Get("Link"))
	if m == nil {
		return ""
	}
	return m[1]
}

func uniqueHandle(prefix string) string {
	return prefix + "-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
}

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
		if first.status != 200 || !strings.HasPrefix(next, "/admin/identities?") || second.status != 200 ||
			json.Unmarshal([]byte(first.body), &page1) != nil || json.Unmarshal([]byte(second.body), &page2) != nil ||
			len(page1) != 2 || len(page2) == 0 || page1[0].ID == page2[0].ID {
			t.Fatalf("첫 페이지 %d %v, 다음 경로 %q, 다음 페이지 %d %s", first.status, first.header, next, second.status, second.body)
		}
	})

	t.Run(a.name+"로 identity의 세션을 모두 만료한다", func(t *testing.T) {
		handle := uniqueHandle("session")
		id := a.createGuest(t, handle)
		login := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-" + handle}},
			`{"method":"password","identifier":"`+handle+`","password":"`+password+`"}`)
		if login.status != 200 || sessionCount(t, id) != 1 {
			t.Fatalf("게스트 로그인 응답: %d %s", login.status, login.body)
		}
		if resp := a.do(t, "DELETE", "/identity/admin/identities/"+id+"/sessions", ""); resp.status != 204 || sessionCount(t, id) != 0 {
			t.Fatalf("세션 만료 응답: %+v", resp)
		}
	})

	t.Run(a.name+"로 identity를 삭제한다", func(t *testing.T) {
		id := ids[len(ids)-1]
		if resp := a.do(t, "DELETE", "/identity/admin/identities/"+id, ""); resp.status != 204 || identityStatus(t, id) != 404 {
			t.Fatalf("삭제 응답: %+v", resp)
		}
	})

	t.Run(a.name+"로 보낸 경로에 ..이 있어도 Envoy가 정규화한 경로가 허용한 경로이면 처리한다", func(t *testing.T) {
		if resp := a.do(t, "DELETE", "/identity/admin/x/../identities/"+ids[0]+"/sessions", ""); !revoked(resp) {
			t.Fatalf("응답: %+v", resp)
		}
	})
}

// revoked는 resp가 세션 만료 요청에 Kratos가 한 응답인지 답한다. Kratos는 세션이 없는 identity에는 본문이 있는 404로 응답한다.
func revoked(resp reply) bool {
	return resp.err == nil && (resp.status == 204 || resp.status == 404 && strings.Contains(resp.body, "Unable to locate the resource"))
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
	{"POST", "/identity/admin/recovery/code"},
	{"GET", "/identity/admin/sessions"},
	{"GET", "/identity/admin/courier/messages"},
	{"GET", "/identity/admin/Identities"},
	{"GET", "/identity/Admin/identities"},
	{"GET", "/identity/ADMIN/identities"},
	{"GET", "/identity/admin//identities"},
	{"GET", "/identity/admin/identities/"},
	{"POST", "/identity/admin/identities/"},
	{"POST", "/identity/admin/identities?x=1"},
	{"DELETE", "/identity/admin/identities%2F{id}"},
	{"DELETE", "/identity/admin/identities/{id}/"},
	{"DELETE", "/identity/admin/identities/{id}/extra"},
	{"DELETE", "/identity/admin/identities/{id}%2Fsessions"},
	{"DELETE", "/identity/admin/identities/{id}%2fcredentials%2fpassword"},
	{"DELETE", "/identity/admin/identities//{id}"},
	{"DELETE", "/identity/admin/identities/{id}/sessions/"},
	{"GET", "/identity/admin/identities/{id}/../../sessions"},
	{"GET", "/identity/admin/keys/hydra.jwt.access-token"},
}

// testAdminRefusals는 a로 보낸 refusedAdminRequests가 본문 없는 404이고 identity가 그대로인지 검사한다. Kratos와 Hydra의 404는
// 본문이 있다.
func testAdminRefusals(t *testing.T, a adminAccess, extra []struct{ method, path string }) {
	id := a.createGuest(t, uniqueHandle("refused"))
	for _, r := range append(refusedAdminRequests, extra...) {
		path := strings.ReplaceAll(r.path, "{id}", id)
		t.Run(a.name+"로 보낸 "+r.method+" "+r.path+" 요청은 Envoy가 404로 응답한다", func(t *testing.T) {
			resp := a.do(t, r.method, path, `{}`)
			if resp.err != nil || resp.status != 404 || resp.body != "" || identityStatus(t, id) != 200 {
				t.Fatalf("응답 %+v", resp)
			}
		})
	}
}

func TestEnvoyWithFeaturesKratosAdminListener(t *testing.T) {
	startIssuer(t)
	startKratosPolicy(t)
	startHooks(t)
	listener := adminAccess{name: "관리 리스너", base: adminURL, header: http.Header{}}
	testAdminOperations(t, listener)
	testAdminRefusals(t, listener, []struct{ method, path string }{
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

// bearer는 token을 담은 Authorization 헤더다.
func bearer(token string) http.Header {
	return http.Header{"Authorization": {"Bearer " + token}}
}

// waitForJWKS는 Envoy가 발급자의 JWKS를 받아 token으로 관리 경로를 호출할 수 있을 때까지 기다린다.
func waitForJWKS(t *testing.T, token string) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		if resp := send(t, "GET", "/identity/admin/identities?page_size=1", bearer(token), ""); resp.status == 200 {
			return
		}
	}
	t.Fatal("Envoy가 JWKS를 받지 못함")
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

	t.Run("sub가 batch인 토큰도 허용한다", func(t *testing.T) {
		if resp := send(t, "GET", "/identity/admin/identities?page_size=1", bearer(issuer.token(t, claims(map[string]any{"sub": "batch"}))), ""); resp.status != 200 {
			t.Fatalf("응답 %d %s", resp.status, resp.body)
		}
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
			if resp.status != c.status || len(found) != 0 {
				t.Fatalf("응답 %d %s, 생성된 identity %d개", resp.status, resp.body, len(found))
			}
		})
	}

	t.Run("유효한 토큰의 요청은 policy 서비스의 요청 제한에 집계하지 않는다", func(t *testing.T) {
		id := public.createGuest(t, uniqueHandle("limit"))
		for i := range 70 {
			if resp := public.do(t, "DELETE", "/identity/admin/identities/"+id+"/sessions", ""); !revoked(resp) {
				t.Fatalf("%d번째 응답 %d %s", i+1, resp.status, resp.body)
			}
		}
	})

	t.Run("공개 리스너의 /admin/clients는 유효한 토큰이 있어도 Hydra 공개 API가 404로 응답한다", func(t *testing.T) {
		resp := send(t, "GET", "/admin/clients", bearer(token), "")
		if resp.status != 404 || !strings.Contains(resp.body, "404 - Route not found") {
			t.Fatalf("응답 %d %s", resp.status, resp.body)
		}
	})
}
