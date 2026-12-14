package consent_test

import (
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
)

// fakeApprovals는 fakeOry 앞에서 Hydra 관리 API의 인가 세션 경로에 답하는 서버다. 세션 목록은 pages의 쪽 순서로 나눠 답하고,
// 다음 쪽이 있으면 Link 헤더에 rel="next"를 둔다. aal2Cookie로 온 whoami에는 Kratos와 같이 403
// session_aal2_required로 답한다.
type fakeApprovals struct {
	*fakeOry
	mu      sync.Mutex
	pages   [][]string
	status  int
	listed  []string // 목록 요청의 subject, page_token
	revoked []string // 철회 요청의 subject, client
}

const aal2Cookie = "ory_kratos_session=aal1"

func (f *fakeApprovals) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/sessions/whoami" && r.Header.Get("Cookie") == aal2Cookie {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":{"id":"session_aal2_required","code":403}}`)
		return
	}
	if r.URL.Path != "/admin/oauth2/auth/sessions/consent" {
		f.fakeOry.ServeHTTP(w, r)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	q := r.URL.Query()
	if r.Method == http.MethodDelete {
		f.revoked = append(f.revoked, q.Get("subject")+" "+q.Get("client"))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	f.listed = append(f.listed, q.Get("subject")+" "+q.Get("page_token"))
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	page, _ := strconv.Atoi(q.Get("page_token"))
	if page+1 < len(f.pages) {
		next := url.Values{"subject": {q.Get("subject")}, "page_token": {strconv.Itoa(page + 1)}}
		w.Header().Add("Link", `</admin/oauth2/auth/sessions/consent?page_token=0>; rel="first",`+
			`</admin/oauth2/auth/sessions/consent?`+next.Encode()+`>; rel="next"`)
	}
	var list []string
	if page < len(f.pages) {
		list = f.pages[page]
	}
	_, _ = io.WriteString(w, "["+strings.Join(list, ",")+"]")
}

// approvalJSON은 Hydra가 답하는 인가 세션 하나다. request는 그 인가 요청 본문, granted는 준 scope, handledAt은 수락한 시각이다.
func approvalJSON(request string, granted []string, handledAt string) string {
	scope := `[]`
	if len(granted) > 0 {
		scope = `["` + strings.Join(granted, `","`) + `"]`
	}
	return `{"consent_request":` + request + `,"grant_scope":` + scope + `,"handled_at":"` + handledAt + `","remember":false}`
}

// newApprovalsService는 f를 Hydra, Kratos로 쓰고 settings인 인가 서비스를 띄우고 승인 목록 주소를 반환한다.
func newApprovalsService(t *testing.T, f *fakeApprovals, settings clientconfig.Settings) string {
	t.Helper()
	return newTestServiceWith(t, f, "", settings) + "/consent/approvals"
}

var meCookie = http.Header{"Cookie": {"ory_kratos_session=me"}}

func TestApprovalsList(t *testing.T) {
	loopback := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("http://127.0.0.1:5000/cb")}.json()
	web := metadataRequest{scope: []string{"mcp:read", "mcp:write"}, query: redirectTo("https://app.example.com/cb")}.json()
	firstParty := consentRequestJSON(false, true)
	firstParty = strings.Replace(firstParty, `"client_id":"client-1"`, `"client_id":"first-party"`, 1)
	f := &fakeApprovals{fakeOry: &fakeOry{sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}, pages: [][]string{
		{
			approvalJSON(web, []string{"mcp:read", "offline_access"}, "2026-12-01T00:00:00Z"),
			approvalJSON(consentRequestJSON(false, false), []string{"openid", "offline_access"}, "2026-12-02T00:00:00Z"),
		},
		{
			approvalJSON(firstParty, []string{"openid"}, "2026-12-04T00:00:00Z"),
			approvalJSON(web, []string{"mcp:read", "mcp:write"}, "2026-12-03T00:00:00Z"),
		},
	}}
	trusted := clientconfig.Default()
	trusted.Trusted = []string{metadataClientID}
	t.Run("클라이언트마다 하나를 마지막 승인이 늦은 순서로 답하고, scope는 승인 전부를 합치며 skip_consent 클라이언트는 넣지 않는다", func(t *testing.T) {
		resp := request(t, "GET", newApprovalsService(t, f, clientconfig.Default()), meCookie, "")
		want := `{"approvals":[` +
			`{"client_id":"` + metadataClientID + `","client_name":"","granted_scope":["mcp:read","offline_access","mcp:write"],` +
			`"handled_at":"2026-12-03T00:00:00Z","client_id_metadata":{"trusted":false,"client_id_host":"app.example.com",` +
			`"declared_name":"예시 앱","read_granted":true,"write_granted":true}},` +
			`{"client_id":"client-1","client_name":"앱","granted_scope":["openid","offline_access"],"handled_at":"2026-12-02T00:00:00Z"}]}`
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, want, resp.body)
		require.Equal(t, []string{"identity-1 ", "identity-1 1"}, f.listed)
	})
	t.Run("믿는 클라이언트는 이름을 보이고, 마지막 승인이 루프백 redirect_uri이면 보이지 않는다", func(t *testing.T) {
		f.pages = [][]string{{approvalJSON(web, []string{"mcp:read"}, "2026-12-01T00:00:00Z")}}
		resp := request(t, "GET", newApprovalsService(t, f, trusted), meCookie, "")
		require.Contains(t, resp.body, `"client_name":"예시 앱"`)
		require.Contains(t, resp.body, `"trusted":true`)
		require.Contains(t, resp.body, `"write_granted":false`)
		f.pages = [][]string{{
			approvalJSON(web, []string{"mcp:read"}, "2026-12-01T00:00:00Z"), approvalJSON(loopback, []string{"mcp:read"}, "2026-12-02T00:00:00Z"),
		}}
		resp = request(t, "GET", newApprovalsService(t, f, trusted), meCookie, "")
		require.Contains(t, resp.body, `"client_name":""`)
		require.Contains(t, resp.body, `"trusted":false`)
	})
	t.Run("승인이 없으면 빈 목록으로 답한다", func(t *testing.T) {
		f.pages = nil
		resp := request(t, "GET", newApprovalsService(t, f, clientconfig.Default()), meCookie, "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"approvals":[]}`, resp.body)
	})
	for name, status := range map[string]int{"500": 500, "404": 404} {
		t.Run("Hydra가 목록 요청에 "+name+"으로 답하면 502로 답한다", func(t *testing.T) {
			g := &fakeApprovals{fakeOry: f.fakeOry, status: status}
			resp := request(t, "GET", newApprovalsService(t, g, clientconfig.Default()), meCookie, "")
			require.Equal(t, 502, resp.status, "응답 %+v", resp)
			require.Equal(t, unavailableJSON, resp.body)
		})
	}
}

func TestApprovalsWithdraw(t *testing.T) {
	f := &fakeApprovals{fakeOry: &fakeOry{sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}}
	address := newApprovalsService(t, f, clientconfig.Default())
	t.Run("세션의 사용자가 그 클라이언트에 준 승인만 철회하고 204로 답한다", func(t *testing.T) {
		resp := request(t, "DELETE", address, jsonHeader("Cookie", "ory_kratos_session=me"), `{"client_id":"`+metadataClientID+`"}`)
		require.Equal(t, 204, resp.status, "응답 %+v", resp)
		require.Empty(t, resp.body)
		require.Equal(t, []string{"identity-1 " + metadataClientID}, f.revoked)
	})
	for name, c := range map[string]struct {
		header http.Header
		body   string
	}{
		"JSON이 아닌 본문":           {http.Header{"Cookie": {"ory_kratos_session=me"}}, `client_id=client-1`},
		"client_id가 없는 본문":      {jsonHeader("Cookie", "ory_kratos_session=me"), `{}`},
		"client_id가 빈 본문":       {jsonHeader("Cookie", "ory_kratos_session=me"), `{"client_id":""}`},
		"client_id가 문자열이 아닌 본문": {jsonHeader("Cookie", "ory_kratos_session=me"), `{"client_id":1}`},
	} {
		t.Run(name+"은 철회하지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
			f.revoked = nil
			resp := request(t, "DELETE", address, c.header, c.body)
			require.Equal(t, 400, resp.status, "응답 %+v", resp)
			require.Equal(t, invalidBodyJSON, resp.body)
			require.Empty(t, f.revoked)
		})
	}
}

func TestApprovalsSession(t *testing.T) {
	f := &fakeApprovals{fakeOry: &fakeOry{sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}}
	address := newApprovalsService(t, f, clientconfig.Default())
	for name, header := range map[string]http.Header{
		"세션이 없는":             {},
		"Kratos가 모르는 세션의":    {"Cookie": {"ory_kratos_session=unknown"}},
		"2단계 인증을 마치지 않은 세션의": {"Cookie": {aal2Cookie}},
	} {
		t.Run(name+" 목록과 철회 요청은 Hydra를 부르지 않고 403 consent_forbidden으로 답한다", func(t *testing.T) {
			list := request(t, "GET", address, header, "")
			withdraw := request(t, "DELETE", address, jsonHeader("Cookie", header.Get("Cookie")), `{"client_id":"client-1"}`)
			for _, resp := range []result{list, withdraw} {
				require.Equal(t, 403, resp.status, "응답 %+v", resp)
				require.Equal(t, forbiddenJSON, resp.body)
			}
			require.Empty(t, f.listed)
			require.Empty(t, f.revoked)
		})
	}
}
