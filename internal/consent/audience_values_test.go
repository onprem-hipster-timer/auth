package consent_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// rawRequestJSON은 skip, 등록된 audience registered, 인가 요청 주소 requestURL을 그대로 넣은 skip_consent 클라이언트의 인가 요청 본문이다.
func rawRequestJSON(skip bool, registered, requestURL string) string {
	return `{"challenge":"c1","subject":"identity-1","skip":` + boolString(skip) + `,"requested_scope":["openid"],` +
		`"requested_access_token_audience":[],"request_url":"` + requestURL + `",` +
		`"client":{"client_id":"client-1","client_name":"앱","skip_consent":true,"audience":` + registered + `}}`
}

func TestStartResourceValues(t *testing.T) {
	const base = "https://auth.example.com/oauth2/auth?client_id=client-1"
	const mcp = "https://mcp.example.com/mcp"
	start := func(t *testing.T, body string) put {
		t.Helper()
		f := &fakeOry{requests: map[string]string{"c1": body}}
		resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
		puts := f.taken()
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Len(t, puts, 1, "수락·거부")
		return puts[0]
	}
	for _, c := range []struct{ name, registered, query string }{
		{"빈 resource", `["` + mcp + `"]`, "&resource="},
		{"등록된 resource와 빈 resource를 함께 보낸", `["` + mcp + `"]`, "&resource=" + mcp + "&resource="},
		{"audience가 null인 클라이언트의 resource", `null`, "&resource=" + mcp},
		{"audience가 빈 클라이언트의 resource", `[]`, "&resource=" + mcp},
		{"퍼센트 인코딩을 풀면 등록된 값과 달라지는 resource", `["` + mcp + `"]`, "&resource=https%3A%2F%2Fmcp.example.com%2Fmcp%2F"},
	} {
		t.Run(c.name+" 요청은 invalid_target으로 거부한다", func(t *testing.T) {
			got := start(t, rawRequestJSON(false, c.registered, base+c.query))
			require.Equal(t, "reject", got.action)
			require.Equal(t, "invalid_target", got.body["error"])
		})
	}
	for _, c := range []struct {
		name, query string
		skip        bool
	}{
		{"같은 resource를 두 번 보낸", "&resource=" + mcp + "&resource=" + mcp, false},
		{"퍼센트 인코딩한 resource를 보낸", "&resource=https%3A%2F%2Fmcp.example.com%2Fmcp", false},
		{"Hydra가 이전 결정을 기억해 skip인", "&resource=" + mcp, true},
	} {
		t.Run(c.name+" 요청은 그 resource 하나를 audience로 수락한다", func(t *testing.T) {
			got := start(t, rawRequestJSON(c.skip, `["`+mcp+`"]`, base+c.query))
			require.Equal(t, "accept", got.action)
			require.Equal(t, []any{mcp}, got.body["grant_access_token_audience"])
		})
	}
	t.Run("Hydra가 이전 결정을 기억해 skip이어도 등록되지 않은 resource는 invalid_target으로 거부한다", func(t *testing.T) {
		got := start(t, rawRequestJSON(true, `["app-api"]`, base+"&resource="+mcp))
		require.Equal(t, "reject", got.action)
		require.Equal(t, "invalid_target", got.body["error"])
	})
	t.Run("이름의 대소문자가 다른 Resource 매개변수는 resource로 보지 않는다", func(t *testing.T) {
		got := start(t, rawRequestJSON(false, `["app-api"]`, base+"&Resource="+mcp))
		require.Equal(t, "accept", got.action)
		require.Equal(t, []any{}, got.body["grant_access_token_audience"])
	})
}

func TestDescribeResourceUnregistered(t *testing.T) {
	t.Run("등록되지 않은 resource가 있는 인가 요청을 인가 화면이 물으면 audience에 그 resource가 없다", func(t *testing.T) {
		f := &fakeOry{
			requests: map[string]string{"c1": resourceRequestJSON(false, `["app-api"]`, `["app-api"]`, "https://mcp.example.com/mcp")},
			sessions: map[string]string{"ory_kratos_session=me": "identity-1"},
		}
		resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent")+"/consent/request?consent_challenge=c1",
			http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.NotContains(t, resp.body, "https://mcp.example.com/mcp")
	})
}

func TestStartMetadataClientResource(t *testing.T) {
	start := func(t *testing.T, m metadataRequest) put {
		t.Helper()
		f := &fakeOry{requests: map[string]string{"c1": m.json()}}
		resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		puts := f.taken()
		require.Len(t, puts, 1, "수락·거부")
		return puts[0]
	}
	for name, resources := range map[string][]string{
		"resource가 없는":          nil,
		"빈 resource만 있는":        {""},
		"등록되지 않은 resource가 있는":  {metadataResource, "https://other.example.com/mcp"},
		"대소문자만 다른 resource를 보낸": {"https://MCP.example.com/mcp"},
		"끝에 /를 붙인 resource를 보낸": {metadataResource + "/"},
	} {
		t.Run("https client_id 클라이언트의 "+name+" 인가 요청은 인가 화면 없이 invalid_target으로 거부한다", func(t *testing.T) {
			query := redirectTo("https://app.example.com/cb")
			query["resource"] = resources
			got := start(t, metadataRequest{scope: []string{"mcp:read"}, query: query})
			require.Equal(t, "reject", got.action)
			require.Equal(t, "invalid_target", got.body["error"])
		})
	}
	t.Run("https client_id 클라이언트가 아닌 클라이언트는 resource 없이도 수락한다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": rawRequestJSON(false, `[]`, "https://auth.example.com/oauth2/auth?client_id=client-1")}}
		resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		puts := f.taken()
		require.Len(t, puts, 1, "수락·거부")
		require.Equal(t, "accept", puts[0].action)
	})
}

func TestDecideMetadataClientResource(t *testing.T) {
	t.Run("https client_id 클라이언트가 resource를 보내면 그 resource를 audience로 수락한다", func(t *testing.T) {
		m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
		f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
		resp := requestPost(t, newTestService(t, f, ""), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		puts := f.taken()
		require.Len(t, puts, 1)
		require.Equal(t, "accept", puts[0].action)
		require.Equal(t, []any{metadataResource}, puts[0].body["grant_access_token_audience"])
	})
	t.Run("https client_id 클라이언트가 resource 없이 보낸 요청을 수락하면 invalid_target으로 거부한다", func(t *testing.T) {
		query := redirectTo("https://app.example.com/cb")
		query["resource"] = nil
		m := metadataRequest{scope: []string{"mcp:read"}, query: query}
		f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
		resp := requestPost(t, newTestService(t, f, ""), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		puts := f.taken()
		require.Len(t, puts, 1)
		require.Equal(t, "reject", puts[0].action)
		require.Equal(t, "invalid_target", puts[0].body["error"])
	})
}
