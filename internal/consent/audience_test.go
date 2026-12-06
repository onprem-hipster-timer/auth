package consent_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// resourceRequestJSON은 클라이언트 audience가 registered이고 인가 요청 주소에 resource 값을 붙인 인가 요청 본문이다.
// requested는 Hydra가 받은 audience, skipConsent는 클라이언트의 skip_consent다.
func resourceRequestJSON(skipConsent bool, requested, registered string, resources ...string) string {
	query := url.Values{"client_id": {"client-1"}, "resource": resources}
	return `{"challenge":"c1","subject":"identity-1","skip":false,"requested_scope":["openid"],` +
		`"requested_access_token_audience":` + requested + `,` +
		`"request_url":"https://auth.example.com/oauth2/auth?` + query.Encode() + `",` +
		`"client":{"client_id":"client-1","client_name":"앱","skip_consent":` + boolString(skipConsent) +
		`,"audience":` + registered + `}}`
}

func TestStartResource(t *testing.T) {
	registered := `["app-api","https://mcp.example.com/mcp","https://mcp.example.com/other"]`
	for _, c := range []struct {
		name, requested string
		resources       []string
		want            []any
	}{
		{"resource만 보낸 요청은 resource를 audience로", `[]`, []string{"https://mcp.example.com/mcp"}, []any{"https://mcp.example.com/mcp"}},
		{"resource를 두 번 보낸 요청은 두 값을 audience로", `[]`,
			[]string{"https://mcp.example.com/mcp", "https://mcp.example.com/other"},
			[]any{"https://mcp.example.com/mcp", "https://mcp.example.com/other"}},
		{"audience와 resource를 함께 보낸 요청은 두 값을 audience로", `["app-api"]`, []string{"https://mcp.example.com/mcp"},
			[]any{"app-api", "https://mcp.example.com/mcp"}},
		{"audience와 같은 resource를 보낸 요청은 그 값 하나를 audience로", `["app-api"]`, []string{"app-api"}, []any{"app-api"}},
		{"resource 없는 요청은 요청한 audience만", `["app-api"]`, nil, []any{"app-api"}},
	} {
		t.Run(c.name+" 수락한다", func(t *testing.T) {
			f := &fakeOry{requests: map[string]string{"c1": resourceRequestJSON(true, c.requested, registered, c.resources...)}}
			resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
			puts := f.taken()
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Len(t, puts, 1, "수락·거부")
			require.Equal(t, "accept", puts[0].action)
			require.Equal(t, c.want, puts[0].body["grant_access_token_audience"])
		})
	}
	for _, c := range []struct{ name, resource string }{
		{"등록된 값과 끝 슬래시만 다른", "https://mcp.example.com/mcp/"},
		{"등록된 값과 기본 포트만 다른", "https://mcp.example.com:443/mcp"},
		{"등록된 값의 앞부분인", "https://mcp.example.com"},
		{"등록된 값과 대소문자만 다른", "https://MCP.example.com/mcp"},
	} {
		t.Run(c.name+" resource는 skip_consent 클라이언트라도 invalid_target으로 거부한다", func(t *testing.T) {
			f := &fakeOry{requests: map[string]string{"c1": resourceRequestJSON(true, `[]`, registered, "https://mcp.example.com/mcp", c.resource)}}
			resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent")+"/consent?consent_challenge=c1", nil, "")
			puts := f.taken()
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://auth.example.com/oauth2/auth?reject=1", resp.location)
			require.Len(t, puts, 1, "수락·거부")
			require.Equal(t, "reject", puts[0].action)
			require.Equal(t, "invalid_target", puts[0].body["error"])
		})
	}
	t.Run("등록되지 않은 resource는 인가 화면이 필요한 클라이언트라도 화면으로 보내지 않고 invalid_target으로 거부한다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": resourceRequestJSON(false, `[]`, `["app-api"]`, "https://mcp.example.com/mcp")}}
		resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent")+"/consent?consent_challenge=c1", nil, "")
		puts := f.taken()
		require.Equal(t, "https://auth.example.com/oauth2/auth?reject=1", resp.location)
		require.Len(t, puts, 1, "수락·거부")
		require.Equal(t, "invalid_target", puts[0].body["error"])
	})
}

func TestDecideResource(t *testing.T) {
	cookie := http.Header{"Cookie": {"ory_kratos_session=me"}}
	sessions := map[string]string{"ory_kratos_session=me": "identity-1"}
	t.Run("인가 화면은 수락할 때 줄 audience를 받고, 수락하면 그 audience로 수락한다", func(t *testing.T) {
		f := &fakeOry{
			requests: map[string]string{"c1": resourceRequestJSON(false, `["app-api"]`, `["app-api","https://mcp.example.com/mcp"]`, "https://mcp.example.com/mcp")},
			sessions: sessions,
		}
		address := newTestService(t, f, "https://app.example.com/consent")
		described := request(t, "GET", address+"/consent/request?consent_challenge=c1", cookie, "")
		require.Equal(t, 200, described.status, "응답 %+v", described)
		require.JSONEq(t, `{"client_id":"client-1","client_name":"앱","requested_access_token_audience":["app-api","https://mcp.example.com/mcp"],`+
			`"requested_scope":["openid"]}`, described.body)
		resp := request(t, "POST", address+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
		puts := f.taken()
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Len(t, puts, 1, "수락·거부")
		require.Equal(t, []any{"app-api", "https://mcp.example.com/mcp"}, puts[0].body["grant_access_token_audience"])
	})
	t.Run("등록되지 않은 resource가 있는 인가 요청은 수락을 골라도 invalid_target으로 거부한다", func(t *testing.T) {
		f := &fakeOry{
			requests: map[string]string{"c1": resourceRequestJSON(false, `[]`, `["app-api"]`, "https://mcp.example.com/mcp")},
			sessions: sessions,
		}
		resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
		puts := f.taken()
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Len(t, puts, 1, "수락·거부")
		require.Equal(t, "reject", puts[0].action)
		require.Equal(t, "invalid_target", puts[0].body["error"])
	})
}
