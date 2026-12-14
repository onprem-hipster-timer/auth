package consent_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
)

// decideScope는 settings로 띄운 인가 서비스에 scope를 요청한 https client_id 클라이언트의 인가 요청을 body로 결정하고, 수락한
// grant_scope를 반환한다. 수락하지 않았으면 테스트가 실패한다.
func decideScope(t *testing.T, scope []string, settings clientconfig.Settings, body string) []any {
	t.Helper()
	m := metadataRequest{scope: scope, query: redirectTo("https://app.example.com/cb")}
	f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
	resp := request(t, "POST", newTestServiceWith(t, f, "", settings)+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), body)
	require.Equal(t, 200, resp.status, "응답 %+v", resp)
	puts := f.taken()
	require.Len(t, puts, 1, "수락·거부")
	require.Equal(t, "accept", puts[0].action)
	granted, _ := puts[0].body["grant_scope"].([]any)
	return granted
}

func TestDecideMetadataClientScope(t *testing.T) {
	all := []string{"mcp:read", "mcp:write", "offline_access"}
	for name, body := range map[string]string{
		"write 없이":  `{"consent_challenge":"c1","accept":true}`,
		"write를 끄고": `{"consent_challenge":"c1","accept":true,"write":false}`,
	} {
		t.Run(name+" 수락하면 쓰기 scope를 빼고 요청한 나머지 scope를 준다", func(t *testing.T) {
			require.Equal(t, []any{"mcp:read", "offline_access"}, decideScope(t, all, clientconfig.Default(), body))
		})
	}
	t.Run("write를 켜고 수락하면 요청한 scope를 모두 준다", func(t *testing.T) {
		got := decideScope(t, all, clientconfig.Default(), `{"consent_challenge":"c1","accept":true,"write":true}`)
		require.Equal(t, []any{"mcp:read", "mcp:write", "offline_access"}, got)
	})
	t.Run("쓰기 scope를 요청하지 않았으면 write를 켜도 주지 않는다", func(t *testing.T) {
		got := decideScope(t, []string{"mcp:read"}, clientconfig.Default(), `{"consent_challenge":"c1","accept":true,"write":true}`)
		require.Equal(t, []any{"mcp:read"}, got)
	})
	t.Run("정한 쓰기 scope 이름을 뺀다", func(t *testing.T) {
		settings := clientconfig.Settings{ReadScope: "files:read", WriteScope: "files:write"}
		got := decideScope(t, []string{"files:read", "files:write", "mcp:write"}, settings, `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, []any{"files:read", "mcp:write"}, got)
	})
	t.Run("write가 불리언이 아닌 본문은 수락·거부하지 않고 400 invalid_request_body로 응답한다", func(t *testing.T) {
		m := metadataRequest{scope: all, query: redirectTo("https://app.example.com/cb")}
		f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
		resp := request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"),
			`{"consent_challenge":"c1","accept":true,"write":"yes"}`)
		require.Equal(t, 400, resp.status, "응답 %+v", resp)
		require.Equal(t, invalidBodyJSON, resp.body)
		require.Empty(t, f.taken())
	})
}

// decideRejected는 scope를 요청한 https client_id 클라이언트의 인가 요청을 body로 결정하고, access_denied로 거부했는지 검사한다.
func decideRejected(t *testing.T, scope []string, body string) {
	t.Helper()
	m := metadataRequest{scope: scope, query: redirectTo("https://app.example.com/cb")}
	f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
	resp := requestPost(t, newTestService(t, f, ""), body)
	require.Equal(t, 200, resp.status, "응답 %+v", resp)
	assertRejected(t, f.taken())
}

func TestDecideMetadataClientNothingGranted(t *testing.T) {
	for name, c := range map[string]struct {
		scope []string
		body  string
	}{
		"쓰기 scope만 요청하고 write를 끄고 수락하면":                 {[]string{"mcp:write"}, `{"consent_challenge":"c1","accept":true}`},
		"쓰기 scope와 offline_access만 요청하고 write를 끄고 수락하면": {[]string{"mcp:write", "offline_access"}, `{"consent_challenge":"c1","accept":true,"write":false}`},
		"offline_access만 요청하고 수락하면":                     {[]string{"offline_access"}, `{"consent_challenge":"c1","accept":true,"write":true}`},
		"scope 없이 요청하고 수락하면":                            {nil, `{"consent_challenge":"c1","accept":true}`},
	} {
		t.Run(name+" 줄 권한이 없어 access_denied로 거부한다", func(t *testing.T) {
			decideRejected(t, c.scope, c.body)
		})
	}
	t.Run("쓰기 scope만 요청하고 write를 켜고 수락하면 쓰기 scope를 준다", func(t *testing.T) {
		got := decideScope(t, []string{"mcp:write"}, clientconfig.Default(), `{"consent_challenge":"c1","accept":true,"write":true}`)
		require.Equal(t, []any{"mcp:write"}, got)
	})
}

func TestDecideOtherClientScope(t *testing.T) {
	t.Run("https client_id가 아닌 클라이언트는 write와 상관없이 요청한 scope를 모두 준다", func(t *testing.T) {
		request := `{"challenge":"c1","subject":"identity-1","requested_scope":["openid","mcp:write"],` +
			`"client":{"client_id":"client-1","client_name":"앱"}}`
		f := &fakeOry{requests: map[string]string{"c1": request}, sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}
		resp := requestPost(t, newTestService(t, f, ""), `{"consent_challenge":"c1","accept":true,"write":false}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		puts := f.taken()
		require.Len(t, puts, 1)
		require.Equal(t, []any{"openid", "mcp:write"}, puts[0].body["grant_scope"])
	})
}

// requestPost는 address의 인가 서비스에 subject의 세션으로 body를 결정으로 보낸 응답이다.
func requestPost(t *testing.T, address, body string) result {
	t.Helper()
	return request(t, "POST", address+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), body)
}

func TestStartMetadataClient(t *testing.T) {
	for _, c := range []struct {
		name              string
		skip, skipConsent bool
	}{{"Hydra가 skip으로 답해도", true, false}, {"클라이언트의 skip_consent가 true여도", false, true}, {"skip이 아니면", false, false}} {
		t.Run(c.name+" https client_id 클라이언트의 인가 요청은 수락하지 않고 인가 화면으로 303 응답한다", func(t *testing.T) {
			m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb"), skip: c.skip, skipConsent: c.skipConsent}
			f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
			resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent")+"/consent?consent_challenge=c1",
				http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://app.example.com/consent?consent_challenge=c1", resp.location)
			require.Empty(t, f.taken())
		})
	}
	t.Run("Hydra가 skip으로 답해도 인가 화면 주소가 없으면 access_denied로 거부한다", func(t *testing.T) {
		m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb"), skip: true}
		f := &fakeOry{requests: map[string]string{"c1": m.json()}}
		resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		assertRejected(t, f.taken())
	})
}
