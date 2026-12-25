package consent_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
)

// optInSettings는 기본 설정에 선택 scope files:share, files:delete를 더한 설정이다.
func optInSettings() clientconfig.Settings {
	s := clientconfig.Default()
	s.OptInScopes = []string{"files:share", "files:delete"}
	return s
}

func TestDescribeMetadataClientOptIn(t *testing.T) {
	t.Run("요청한 선택 scope를 설정 순서로 opt_in_requested에 담는다", func(t *testing.T) {
		got := describeMetadata(t, metadataRequest{scope: []string{"files:delete", "mcp:read", "files:share", "files:other"},
			query: redirectTo("https://app.example.com/cb")}, optInSettings())
		require.Equal(t, []any{"files:share", "files:delete"}, got["client_id_metadata"].(map[string]any)["opt_in_requested"])
	})
	t.Run("선택 scope를 요청하지 않았으면 opt_in_requested가 없다", func(t *testing.T) {
		got := describeMetadata(t, metadataRequest{scope: []string{"mcp:read", "mcp:write"}, query: redirectTo("https://app.example.com/cb")},
			optInSettings())
		require.NotContains(t, got["client_id_metadata"], "opt_in_requested")
	})
	t.Run("선택 scope를 정하지 않았으면 같은 이름을 요청해도 opt_in_requested가 없다", func(t *testing.T) {
		got := describeMetadata(t, metadataRequest{scope: []string{"mcp:read", "files:share"}, query: redirectTo("https://app.example.com/cb")},
			clientconfig.Default())
		require.NotContains(t, got["client_id_metadata"], "opt_in_requested")
	})
}

func TestDecideMetadataClientOptIn(t *testing.T) {
	read := []string{"mcp:read", "files:share", "offline_access"}
	for name, c := range map[string]struct {
		scope []string
		body  string
		want  []any
	}{
		"요청한 선택 scope를 켜고 수락하면 그 scope를 준다": {read,
			`{"consent_challenge":"c1","accept":true,"opt_in":["files:share"]}`, []any{"mcp:read", "files:share", "offline_access"}},
		"요청한 선택 scope를 켜지 않고 수락하면 그 scope를 주지 않는다": {read,
			`{"consent_challenge":"c1","accept":true}`, []any{"mcp:read", "offline_access"}},
		"opt_in이 빈 목록이면 선택 scope를 주지 않는다": {read,
			`{"consent_challenge":"c1","accept":true,"opt_in":[]}`, []any{"mcp:read", "offline_access"}},
		"opt_in이 null이면 선택 scope를 주지 않는다": {read,
			`{"consent_challenge":"c1","accept":true,"opt_in":null}`, []any{"mcp:read", "offline_access"}},
		"요청하지 않은 선택 scope를 켜도 그 scope를 주지 않는다": {[]string{"mcp:read"},
			`{"consent_challenge":"c1","accept":true,"opt_in":["files:share"]}`, []any{"mcp:read"}},
		"요청하지 않은 scope를 opt_in에 담아도 주지 않는다": {[]string{"mcp:read"},
			`{"consent_challenge":"c1","accept":true,"opt_in":["files:other","mcp:write"]}`, []any{"mcp:read"}},
		"openid, offline, offline_access를 요청하고 수락하면 모두 준다": {[]string{"mcp:read", "openid", "offline", "offline_access"},
			`{"consent_challenge":"c1","accept":true}`, []any{"mcp:read", "openid", "offline", "offline_access"}},
		"두 선택 scope 중 하나만 켜면 그 scope만 준다": {[]string{"mcp:read", "files:share", "files:delete"},
			`{"consent_challenge":"c1","accept":true,"opt_in":["files:delete"]}`, []any{"mcp:read", "files:delete"}},
		"두 선택 scope를 모두 켜면 둘 다 준다": {[]string{"mcp:read", "files:share", "files:delete"},
			`{"consent_challenge":"c1","accept":true,"opt_in":["files:delete","files:share"]}`, []any{"mcp:read", "files:share", "files:delete"}},
		"선택 scope만 요청하고 켜고 수락하면 그 scope를 준다": {[]string{"files:share"},
			`{"consent_challenge":"c1","accept":true,"opt_in":["files:share"]}`, []any{"files:share"}},
		"설정에 없는 scope를 요청하면 opt_in에 담아도 주지 않는다": {[]string{"mcp:read", "files:other"},
			`{"consent_challenge":"c1","accept":true,"opt_in":["files:other"]}`, []any{"mcp:read"}},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, c.want, decideScope(t, c.scope, optInSettings(), c.body))
		})
	}
}

func TestDecideMetadataClientWriteAndOptIn(t *testing.T) {
	all := []string{"mcp:read", "mcp:write", "files:share"}
	for name, c := range map[string]struct {
		body string
		want []any
	}{
		"쓰기와 선택 scope를 모두 끄면 읽기만 준다":             {`{"consent_challenge":"c1","accept":true}`, []any{"mcp:read"}},
		"쓰기만 켜면 선택 scope를 주지 않는다":                {`{"consent_challenge":"c1","accept":true,"write":true}`, []any{"mcp:read", "mcp:write"}},
		"선택 scope만 켜면 쓰기 scope를 주지 않는다":          {`{"consent_challenge":"c1","accept":true,"opt_in":["files:share"]}`, []any{"mcp:read", "files:share"}},
		"쓰기와 선택 scope를 모두 켜면 셋 다 준다":             {`{"consent_challenge":"c1","accept":true,"write":true,"opt_in":["files:share"]}`, []any{"mcp:read", "mcp:write", "files:share"}},
		"opt_in에 쓰기 scope를 담아도 쓰기 scope는 주지 않는다": {`{"consent_challenge":"c1","accept":true,"opt_in":["mcp:write"]}`, []any{"mcp:read"}},
	} {
		t.Run("쓰기와 선택 scope를 요청하고 "+name, func(t *testing.T) {
			require.Equal(t, c.want, decideScope(t, all, optInSettings(), c.body))
		})
	}
}

func TestDecideMetadataClientOptInBody(t *testing.T) {
	read := []string{"mcp:read", "files:share", "offline_access"}
	for name, scope := range map[string][]string{
		"선택 scope와 offline_access를 요청하고 선택 scope를 켜지 않고":            {"files:share", "offline_access"},
		"쓰기 scope와 openid, offline, offline_access를 요청하고 쓰기를 켜지 않고": {"mcp:write", "openid", "offline", "offline_access"},
		"openid만 요청하고":         {"openid"},
		"offline만 요청하고":        {"offline"},
		"offline_access만 요청하고": {"offline_access"},
		"설정에 없는 scope만 요청하고":   {"files:other", "offline_access"},
	} {
		t.Run(name+" 수락하면 줄 권한이 없어 access_denied로 거부한다", func(t *testing.T) {
			m := metadataRequest{scope: scope, query: redirectTo("https://app.example.com/cb")}
			f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
			resp := requestPost(t, newTestServiceWith(t, f, "", optInSettings()), `{"consent_challenge":"c1","accept":true}`)
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			assertRejected(t, f.taken())
		})
	}
	for name, body := range map[string]string{
		"opt_in이 목록이 아닌 본문":         `{"consent_challenge":"c1","accept":true,"opt_in":"files:share"}`,
		"opt_in에 문자열이 아닌 항목이 있는 본문": `{"consent_challenge":"c1","accept":true,"opt_in":[true]}`,
	} {
		t.Run(name+"은 수락·거부하지 않고 400 invalid_request_body로 응답한다", func(t *testing.T) {
			m := metadataRequest{scope: read, query: redirectTo("https://app.example.com/cb")}
			f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
			resp := requestPost(t, newTestServiceWith(t, f, "", optInSettings()), body)
			require.Equal(t, 400, resp.status, "응답 %+v", resp)
			require.Equal(t, invalidBodyJSON, resp.body)
			require.Empty(t, f.taken())
		})
	}
}

func TestDecideOtherClientOptIn(t *testing.T) {
	t.Run("https client_id가 아닌 클라이언트는 opt_in과 상관없이 요청한 scope를 모두 준다", func(t *testing.T) {
		request := `{"challenge":"c1","subject":"identity-1","requested_scope":["openid","files:share","files:other"],` +
			`"client":{"client_id":"client-1","client_name":"앱"}}`
		f := &fakeOry{requests: map[string]string{"c1": request}, sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}
		resp := requestPost(t, newTestServiceWith(t, f, "", optInSettings()), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		puts := f.taken()
		require.Len(t, puts, 1)
		require.Equal(t, []any{"openid", "files:share", "files:other"}, puts[0].body["grant_scope"])
	})
}

func TestStartMetadataClientOptIn(t *testing.T) {
	for _, c := range []struct {
		name              string
		skip, skipConsent bool
	}{{"Hydra가 skip으로 답해도", true, false}, {"클라이언트의 skip_consent가 true여도", false, true}} {
		t.Run(c.name+" 선택 scope를 요청한 https client_id 클라이언트의 인가 요청은 수락하지 않고 인가 화면으로 303 응답한다", func(t *testing.T) {
			m := metadataRequest{scope: []string{"mcp:read", "files:share"}, query: redirectTo("https://app.example.com/cb"),
				skip: c.skip, skipConsent: c.skipConsent}
			f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
			resp := request(t, "GET", newTestServiceWith(t, f, "https://app.example.com/consent", optInSettings())+"/consent?consent_challenge=c1",
				http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://app.example.com/consent?consent_challenge=c1", resp.location)
			require.Empty(t, f.taken())
		})
	}
}

func TestApprovalsListOptIn(t *testing.T) {
	web := metadataRequest{scope: []string{"mcp:read", "files:share", "files:delete"}, query: redirectTo("https://app.example.com/cb")}.json()
	f := &fakeApprovals{fakeOry: &fakeOry{sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}}
	t.Run("준 선택 scope를 승인 전부에서 모아 설정 순서로 opt_in_granted에 담는다", func(t *testing.T) {
		f.pages = [][]string{{
			approvalJSON(web, []string{"mcp:read", "files:delete"}, "2026-12-01T00:00:00Z"),
			approvalJSON(web, []string{"mcp:read", "files:share"}, "2026-12-02T00:00:00Z"),
		}}
		resp := request(t, "GET", newApprovalsService(t, f, optInSettings()), meCookie, "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Contains(t, resp.body, `"write_granted":false,"opt_in_granted":["files:share","files:delete"]}`)
	})
	t.Run("선택 scope를 주지 않았으면 opt_in_granted가 없다", func(t *testing.T) {
		f.pages = [][]string{{approvalJSON(web, []string{"mcp:read"}, "2026-12-01T00:00:00Z")}}
		resp := request(t, "GET", newApprovalsService(t, f, optInSettings()), meCookie, "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Contains(t, resp.body, `"write_granted":false}`)
		require.NotContains(t, resp.body, "opt_in_granted")
	})
}
