package consent_test

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
)

// offlineClients는 테스트할 클라이언트의 이름마다 scope를 요청한 인가 요청 본문을 만드는 함수다. 모두 mcp:read를 함께 요청한다.
var offlineClients = map[string]func(scope ...string) string{
	"일반 클라이언트가 ": func(scope ...string) string {
		list := `"mcp:read","` + strings.Join(scope, `","`) + `"`
		return strings.Replace(consentRequestJSON(false, false), `"openid","offline_access"`, list, 1)
	},
	"https client_id 클라이언트가 ": func(scope ...string) string {
		return metadataRequest{scope: append([]string{"mcp:read"}, scope...), query: redirectTo("https://app.example.com/cb")}.json()
	},
}

// offlineOry는 인가 요청 c1이 body이고 2단계 인증을 마친 subject의 세션이 있는 fakeOry다.
func offlineOry(body string) *fakeOry {
	return &fakeOry{requests: map[string]string{"c1": body},
		sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
}

func TestDescribeOffline(t *testing.T) {
	for client, body := range offlineClients {
		for name, scope := range map[string][]string{
			"offline만 요청하면 requested_scope에 offline_access로 적는다":                      {"offline"},
			"offline_access만 요청하면 requested_scope에 그대로 적는다":                           {"offline_access"},
			"offline과 offline_access를 요청하면 requested_scope에 offline_access를 한 번만 적는다": {"offline", "offline_access"},
		} {
			t.Run(client+name, func(t *testing.T) {
				var got struct {
					Scope []string `json:"requested_scope"`
				}
				require.NoError(t, json.Unmarshal([]byte(requestJSON(t, newTestService(t, offlineOry(body(scope...)), ""))), &got))
				require.Equal(t, []string{"mcp:read", "offline_access"}, got.Scope)
			})
		}
	}
}

func TestDecideOffline(t *testing.T) {
	for client, body := range offlineClients {
		for name, scope := range map[string][]string{
			"offline만 요청하고":                 {"offline"},
			"offline과 offline_access를 요청하고": {"offline", "offline_access"},
		} {
			t.Run(client+name+" 사용자가 수락하면 요청한 이름 그대로 허용하고 계정 접근 기록에 쓴다", func(t *testing.T) {
				f, records := offlineOry(body(scope...)), &recordBuffer{}
				resp := requestPost(t, newRecordedService(t, f, "", clientconfig.Default(), records), `{"consent_challenge":"c1","accept":true}`)
				require.Equal(t, 200, resp.status, "응답 %+v", resp)
				puts := f.taken()
				require.Len(t, puts, 1, "수락·거부")
				require.Equal(t, "accept", puts[0].action)
				want := []any{"mcp:read"}
				for _, s := range scope {
					want = append(want, s)
				}
				require.Equal(t, want, puts[0].body["grant_scope"])
				lines := records.lines()
				require.Len(t, lines, 1)
				require.Contains(t, lines[0], `"scope":["mcp:read","`+strings.Join(scope, `","`)+`"]`)
			})
		}
	}
}

func TestApprovalsListOffline(t *testing.T) {
	for client, body := range offlineClients {
		for name, granted := range map[string][][]string{
			"offline만 받았으면 granted_scope에 offline_access로 적는다":                                     {{"mcp:read", "offline"}},
			"offline_access만 받았으면 granted_scope에 그대로 적는다":                                          {{"mcp:read", "offline_access"}},
			"한 승인에서 두 이름을 모두 받았으면 granted_scope에 offline_access를 한 번만 적는다":                         {{"mcp:read", "offline", "offline_access"}},
			"한 승인에서 offline, 다른 승인에서 offline_access를 받았으면 granted_scope에 offline_access를 한 번만 적는다": {{"mcp:read", "offline"}, {"mcp:read", "offline_access"}},
		} {
			t.Run(client+name, func(t *testing.T) {
				f := &fakeApprovals{fakeOry: offlineOry(""), pages: [][]string{{}}}
				for _, scope := range granted {
					f.pages[0] = append(f.pages[0], approvalJSON(body("offline"), scope, "2026-12-01T00:00:00Z"))
				}
				resp := request(t, "GET", newApprovalsService(t, f, clientconfig.Default()), meCookie, "")
				require.Equal(t, 200, resp.status, "응답 %+v", resp)
				require.Equal(t, 1, strings.Count(resp.body, `"granted_scope"`), "응답 %s", resp.body)
				require.Contains(t, resp.body, `"granted_scope":["mcp:read","offline_access"]`)
			})
		}
	}
}
