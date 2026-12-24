package clientid_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

const (
	appID       = "https://app.example.com/client.json"
	appCallback = "https://app.example.com/callback"
)

var (
	codeOnly    = []string{"authorization_code"}
	codeRefresh = []string{"authorization_code", "refresh_token"}
)

// document는 받는 문서의 필드를 changes로 바꾼 본문이다. 값이 nil인 필드는 뺀다.
func document(t *testing.T, changes map[string]any) []byte {
	t.Helper()
	fields := map[string]any{
		"client_id":                  appID,
		"redirect_uris":              []string{appCallback},
		"token_endpoint_auth_method": "none",
	}
	for name, v := range changes {
		if v == nil {
			delete(fields, name)
		} else {
			fields[name] = v
		}
	}
	body, err := json.Marshal(fields)
	require.NoError(t, err)
	return body
}

func parse(t *testing.T, changes map[string]any) (clientid.Client, error) {
	t.Helper()
	return clientid.Parse(appID, document(t, changes))
}

// parsed는 field를 value로 바꾼 문서를 읽은 Client다.
func parsed(t *testing.T, field string, value any) clientid.Client {
	t.Helper()
	client, err := parse(t, map[string]any{field: value})
	require.NoError(t, err)
	return client
}

func requireInvalid(t *testing.T, err error) {
	t.Helper()
	requireFailure(t, err, clientid.ReasonInvalidDocument, false)
}

func TestParseRealDocuments(t *testing.T) {
	none := clientid.Auth{Method: "none"}
	documents := []struct {
		file, clientID, name string
		redirects            []clientid.RedirectURI
		loopbackOnly         bool
		auth                 clientid.Auth
	}{
		{"claude-code.json", "https://claude.ai/oauth/claude-code-client-metadata", "Claude Code",
			[]clientid.RedirectURI{{"http://localhost/callback", true}, {"http://127.0.0.1/callback", true}}, true, none},
		{"claude-mcp.json", "https://claude.ai/oauth/mcp-oauth-client-metadata", "Claude",
			[]clientid.RedirectURI{{"https://claude.ai/api/mcp/auth_callback", false}}, false, none},
		{"chatgpt.json", "https://chatgpt.com/oauth/client.json", "ChatGPT",
			[]clientid.RedirectURI{{"https://chatgpt.com/connector_platform_oauth_redirect", false}}, false,
			clientid.Auth{Method: "private_key_jwt", SigningAlg: "RS256", KeysURI: "https://chatgpt.com/oauth/jwks.json"}},
		{"vscode.json", "https://vscode.dev/oauth/client-metadata.json", "Visual Studio Code",
			[]clientid.RedirectURI{{"http://127.0.0.1:33418/", true}, {"https://vscode.dev/redirect", false}}, false, none},
		{"copilot-cli.json", "https://github.com/copilot/cli/client-metadata.json", "GitHub Copilot CLI",
			[]clientid.RedirectURI{{"http://127.0.0.1/", true}, {"http://127.0.0.1/callback", true}}, true, none},
	}
	for _, d := range documents {
		body, err := os.ReadFile(filepath.Join("testdata", d.file))
		require.NoError(t, err)
		t.Run(d.file+" 문서를 읽으면 이름, grant type, redirect URI, 인증 방식이 문서대로다", func(t *testing.T) {
			client, err := clientid.Parse(d.clientID, body)
			require.NoError(t, err)
			assert.Equal(t, clientid.Client{ID: d.clientID, Name: d.name, GrantTypes: codeRefresh, RedirectURIs: d.redirects, Auth: d.auth}, client)
			assert.Equal(t, d.loopbackOnly, client.LoopbackOnly())
		})
		t.Run(d.file+" 문서를 다른 주소의 문서로 읽으면 client_id가 다르다는 오류다", func(t *testing.T) {
			_, err := clientid.Parse(d.clientID+"/", body)
			requireFailure(t, err, clientid.ReasonClientIDMismatch, false)
		})
	}
}

func TestParseClientID(t *testing.T) {
	mismatched := []string{appID + "/", "https://APP.example.com/client.json", "http://app.example.com/client.json", ""}
	for _, id := range mismatched {
		t.Run("문서의 client_id가 "+id+"이면 client_id가 다르다는 오류다", func(t *testing.T) {
			_, err := parse(t, map[string]any{"client_id": id})
			requireFailure(t, err, clientid.ReasonClientIDMismatch, false)
		})
	}
	t.Run("client_id가 없는 문서는 받지 않는다", func(t *testing.T) {
		_, err := parse(t, map[string]any{"client_id": nil})
		requireInvalid(t, err)
	})
}

func TestParseSecrets(t *testing.T) {
	values := map[string]any{"문자열": "secret", "빈 문자열": "", "0": 0, "null": jsontext.Value("null"), "빈 객체": map[string]any{}}
	for _, field := range []string{"client_secret", "client_secret_expires_at"} {
		for name, v := range values {
			t.Run(field+"가 "+name+"인 문서는 받지 않는다", func(t *testing.T) {
				_, err := parse(t, map[string]any{field: v})
				requireInvalid(t, err)
			})
		}
	}
}

func TestParseGrantTypes(t *testing.T) {
	accepted := []struct {
		name  string
		value any
		want  []string
	}{
		{"없으면", nil, codeOnly},
		{"authorization_code 하나이면", codeOnly, codeOnly},
		{"refresh_token이 앞에 있으면", []string{"refresh_token", "authorization_code"}, codeRefresh},
		{"다른 grant type이 섞여 있으면", []string{"urn:ietf:params:oauth:grant-type:jwt-bearer", "authorization_code",
			"urn:ietf:params:oauth:grant-type:device_code", "client_credentials"}, codeOnly},
		{"authorization_code가 두 번 있으면", []string{"authorization_code", "authorization_code"}, codeOnly},
	}
	for _, a := range accepted {
		t.Run("grant_types가 "+a.name+" authorization_code와 refresh_token만 이 순서로 남는다", func(t *testing.T) {
			assert.Equal(t, a.want, parsed(t, "grant_types", a.value).GrantTypes)
		})
	}
	refused := map[string][]string{
		"빈 배열": {}, "refresh_token만 있는 배열": {"refresh_token"}, "implicit만 있는 배열": {"implicit"},
		"대문자가 섞인 authorization_code": {"Authorization_code"},
	}
	for name, v := range refused {
		t.Run("grant_types가 "+name+"인 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{"grant_types": v})
			requireInvalid(t, err)
		})
	}
}

func TestParseResponseTypes(t *testing.T) {
	accepted := map[string]any{"없음": nil, "code 하나": []string{"code"}, "code와 token": []string{"token", "code"}}
	for name, v := range accepted {
		t.Run("response_types가 "+name+"인 문서는 받는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{"response_types": v})
			assert.NoError(t, err)
		})
	}
	refused := map[string][]string{"빈 배열": {}, "token 하나": {"token"}, "code id_token 하나": {"code id_token"}, "CODE 하나": {"CODE"}}
	for name, v := range refused {
		t.Run("response_types가 "+name+"인 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{"response_types": v})
			requireInvalid(t, err)
		})
	}
}
