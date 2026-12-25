package consent_test

import (
	"encoding/json/v2"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
)

const (
	metadataClientID = "https://app.example.com/oauth/client.json"
	// metadataResource는 metadataRequest의 클라이언트에 audience로 등록되어 있고, 인가 요청이 따로 정하지 않으면 보내는 resource다.
	metadataResource = "https://mcp.example.com/mcp"
)

// metadataRequest는 client_id가 https 주소인 클라이언트의 인가 요청이다. 문서로 만든 Hydra 클라이언트(owner
// client-id-metadata-document)이고, 인가 요청 주소의 redirect_uri와 쿼리 매개변수는 query, metadata의 new_domain은
// newDomain(빈 값이면 metadata 없음)이다. query에 resource 키가 없으면 resource로 metadataResource를 보낸다.
type metadataRequest struct {
	scope       []string
	query       url.Values
	newDomain   string
	skip        bool
	skipConsent bool
}

func (m metadataRequest) json() string {
	query := url.Values{"client_id": {metadataClientID}, "response_type": {"code"}}
	if _, ok := m.query["resource"]; !ok {
		query["resource"] = []string{metadataResource}
	}
	for k, v := range m.query {
		query[k] = v
	}
	client := map[string]any{"client_id": metadataClientID, "client_name": "예시 앱", "owner": "client-id-metadata-document",
		"skip_consent": m.skipConsent, "audience": []string{metadataResource}}
	if m.newDomain != "" {
		client["metadata"] = map[string]any{"new_domain": m.newDomain}
	}
	out, _ := json.Marshal(map[string]any{
		"challenge": "c1", "subject": "identity-1", "skip": m.skip, "requested_scope": m.scope,
		"requested_access_token_audience": []string{}, "client": client,
		"request_url": "https://auth.example.com/oauth2/auth?" + query.Encode(),
	})
	return string(out)
}

// redirectTo는 redirect_uri만 담은 쿼리다.
func redirectTo(uri string) url.Values { return url.Values{"redirect_uri": {uri}} }

// describeMetadata는 settings로 띄운 인가 서비스에 m의 인가 요청 값을 subject의 세션으로 요청한 응답 본문을 읽은 값이다.
func describeMetadata(t *testing.T, m metadataRequest, settings clientconfig.Settings) map[string]any {
	t.Helper()
	f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
	resp := request(t, "GET", newTestServiceWith(t, f, "", settings)+"/consent/request?consent_challenge=c1",
		http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
	require.Equal(t, 200, resp.status, "응답 %+v", resp)
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(resp.body), &out))
	return out
}

func trusting(ids ...string) clientconfig.Settings {
	s := clientconfig.Default()
	s.Trusted = ids
	return s
}

func TestDescribeMetadataClient(t *testing.T) {
	all := []string{"mcp:read", "mcp:write", "offline_access"}
	t.Run("믿는 목록에 없는 클라이언트는 이름 없이 client_id 호스트, 문서의 이름, redirect 호스트, 요청한 권한을 반환한다", func(t *testing.T) {
		got := describeMetadata(t, metadataRequest{scope: all, query: redirectTo("https://cb.example.net/done"), newDomain: "yes"},
			clientconfig.Default())
		require.Equal(t, map[string]any{
			"client_id": metadataClientID, "client_name": "", "requested_access_token_audience": []any{metadataResource},
			"requested_scope": []any{"mcp:read", "mcp:write", "offline_access"},
			"client_id_metadata": map[string]any{
				"trusted": false, "client_id_host": "app.example.com", "declared_name": "예시 앱", "redirect_host": "cb.example.net",
				"loopback_redirect": false, "new_domain": "yes", "read_requested": true, "write_requested": true,
			},
		}, got)
	})
	t.Run("믿는 목록에 있는 클라이언트는 이름을 반환하고 trusted가 true다", func(t *testing.T) {
		got := describeMetadata(t, metadataRequest{scope: all, query: redirectTo("https://app.example.com/cb"), newDomain: "no"},
			trusting(metadataClientID))
		require.Equal(t, "예시 앱", got["client_name"])
		require.Equal(t, true, got["client_id_metadata"].(map[string]any)["trusted"])
	})
	t.Run("믿는 목록과 client_id가 글자 하나라도 다르면 믿지 않는다", func(t *testing.T) {
		got := describeMetadata(t, metadataRequest{scope: all, query: redirectTo("https://app.example.com/cb")},
			trusting(metadataClientID+"/", "https://app.example.com/oauth/other.json"))
		require.Empty(t, got["client_name"])
		require.Equal(t, false, got["client_id_metadata"].(map[string]any)["trusted"])
	})
	for redirectURI, host := range map[string]string{
		"http://localhost:49152/cb": "localhost", "http://[::1]:49152/cb": "::1", "http://127.0.0.1:49152/cb": "127.0.0.1",
		"HTTP://user@127.0.0.1:49152/cb": "127.0.0.1",
	} {
		t.Run(redirectURI+" redirect URI로 온 믿는 클라이언트의 요청은 이름 없이 루프백 redirect와 그 호스트를 반환한다", func(t *testing.T) {
			got := describeMetadata(t, metadataRequest{scope: all, query: redirectTo(redirectURI)}, trusting(metadataClientID))
			require.Empty(t, got["client_name"])
			metadata := got["client_id_metadata"].(map[string]any)
			require.Equal(t, false, metadata["trusted"])
			require.Equal(t, true, metadata["loopback_redirect"])
			require.Equal(t, host, metadata["redirect_host"])
		})
	}
	t.Run("metadata에 new_domain이 없으면 unknown이다", func(t *testing.T) {
		got := describeMetadata(t, metadataRequest{scope: all, query: redirectTo("https://app.example.com/cb")}, clientconfig.Default())
		require.Equal(t, "unknown", got["client_id_metadata"].(map[string]any)["new_domain"])
	})
	t.Run("읽기 scope만 요청하면 write_requested가 false다", func(t *testing.T) {
		got := describeMetadata(t, metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")},
			clientconfig.Default())
		metadata := got["client_id_metadata"].(map[string]any)
		require.Equal(t, []any{true, false}, []any{metadata["read_requested"], metadata["write_requested"]})
	})
	t.Run("정한 scope 이름으로 요청한 권한을 읽는다", func(t *testing.T) {
		settings := clientconfig.Settings{ReadScope: "files:read", WriteScope: "files:write"}
		got := describeMetadata(t, metadataRequest{scope: []string{"files:write", "mcp:read"}, query: redirectTo("https://app.example.com/cb")},
			settings)
		metadata := got["client_id_metadata"].(map[string]any)
		require.Equal(t, []any{false, true}, []any{metadata["read_requested"], metadata["write_requested"]})
	})
}

func TestDescribeMetadataLocalhost(t *testing.T) {
	t.Run("127.0.0.1 표기로 바꿔 보낸 localhost redirect URI의 요청은 클라이언트가 보낸 호스트를 반환한다", func(t *testing.T) {
		query := redirectTo("http://127.0.0.1:49152/cb")
		query.Set("loopback_redirect_host", "localhost")
		got := describeMetadata(t, metadataRequest{scope: []string{"mcp:read"}, query: query}, clientconfig.Default())
		metadata := got["client_id_metadata"].(map[string]any)
		require.Equal(t, true, metadata["loopback_redirect"])
		require.Equal(t, "localhost", metadata["redirect_host"])
	})
}

func TestDescribeOtherRequests(t *testing.T) {
	all := []string{"mcp:read", "mcp:write", "offline_access"}
	t.Run("인가 요청 주소에 redirect_uri가 없으면 502로 응답한다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": metadataRequest{scope: all}.json()},
			sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
		resp := request(t, "GET", newTestService(t, f, "")+"/consent/request?consent_challenge=c1",
			http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
	})
	t.Run("owner가 다른 https client_id 클라이언트는 다른 클라이언트와 같은 값만 반환한다", func(t *testing.T) {
		request := `{"challenge":"c1","subject":"identity-1","requested_scope":["mcp:write"],` +
			`"client":{"client_id":"` + metadataClientID + `","client_name":"등록한 앱","owner":"operator"}}`
		f := &fakeOry{requests: map[string]string{"c1": request}, sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}
		resp := requestJSON(t, newTestService(t, f, ""))
		require.Equal(t, `{"client_id":"`+metadataClientID+`","client_name":"등록한 앱","requested_access_token_audience":[],`+
			`"requested_scope":["mcp:write"]}`, resp)
	})
}

// requestJSON은 address의 인가 서비스에 c1의 인가 요청 값을 subject의 세션으로 요청한 200 응답 본문이다.
func requestJSON(t *testing.T, address string) string {
	t.Helper()
	resp := request(t, "GET", address+"/consent/request?consent_challenge=c1", http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
	require.Equal(t, 200, resp.status, "응답 %+v", resp)
	return resp.body
}
