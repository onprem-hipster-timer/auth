package oauthflow_test

import (
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

const (
	chatGPT    = "https://chatgpt.com/oauth/client.json"
	chatGPTApp = "https://chatgpt.com/oauth/app-1/client.json"
)

// newChatGPTEnv는 private_key_jwt를 고르고 methods(쉼표로 나눈 JSON 문자열)를 지원하는 id의 문서로 답하는 문서 서버와 빈 Hydra로
// Service를 띄운다.
func newChatGPTEnv(t *testing.T, id, methods string) *env {
	t.Helper()
	e := &env{doc: &docServer{}, hydra: &hydraAdmin{clients: map[string]map[string]any{}}}
	e.doc.set(200, `{"client_id":"`+id+`","redirect_uris":["`+callback+`"],"grant_types":["authorization_code","refresh_token"],`+
		`"token_endpoint_auth_method":"private_key_jwt","token_endpoint_auth_methods_supported":[`+methods+`],`+
		`"token_endpoint_auth_signing_alg":"RS256","jwks_uri":"https://chatgpt.com/oauth/jwks.json"}`, "max-age=300")
	e.doc.Server = httptest.NewTLSServer(e.doc)
	t.Cleanup(e.doc.Close)
	admin := httptest.NewServer(e.hydra)
	t.Cleanup(admin.Close)
	e.admin = admin.URL
	e.service = oauthflow.New(clientidtest.Listener(t, e.doc.Server, "chatgpt.com"), e.admin, clientconfig.Default())
	return e
}

// chatGPTPath는 id 클라이언트가 PKCE 값을 담아 보내는 인가 요청의 :path다.
func chatGPTPath(id string) string {
	return "/oauth2/auth?" + url.Values{"client_id": {id}, "response_type": {"code"}, "redirect_uri": {callback},
		"code_challenge": {"challenge"}, "code_challenge_method": {"S256"}}.Encode()
}

func TestAuthorizeChatGPTApp(t *testing.T) {
	const both = `"none","private_key_jwt"`
	for _, c := range []struct{ name, id, methods, want string }{
		{"none도 지원하는 ChatGPT 앱별 문서는 none", chatGPTApp, both, "none"},
		{"private_key_jwt만 지원하는 ChatGPT 앱별 문서는 private_key_jwt", chatGPTApp, `"private_key_jwt"`, "private_key_jwt"},
		{"none도 지원하는 ChatGPT 문서는 private_key_jwt", chatGPT, both, "private_key_jwt"},
	} {
		t.Run(c.name+" 클라이언트로 등록한다", func(t *testing.T) {
			e := newChatGPTEnv(t, c.id, c.methods)
			_, err := e.service.Authorize(t.Context(), chatGPTPath(c.id))
			require.NoError(t, err)
			requireAuthMethod(t, e.hydra.clients[c.id], c.want)
		})
	}
	t.Run("private_key_jwt로 등록되어 있던 ChatGPT 앱별 클라이언트는 다음 토큰 요청에서 none으로 바꾼다", func(t *testing.T) {
		e := newChatGPTEnv(t, chatGPTApp, both)
		_, err := e.service.Authorize(t.Context(), chatGPTPath(chatGPTApp))
		require.NoError(t, err)
		stored := e.hydra.clients[chatGPTApp]
		stored["token_endpoint_auth_method"], stored["token_endpoint_auth_signing_alg"] = "private_key_jwt", "RS256"
		stored["jwks_uri"] = "http://127.0.0.1:8083/chatgpt.com/oauth/jwks.json"
		e.hydra.took()
		again := oauthflow.New(clientidtest.Listener(t, e.doc.Server, "chatgpt.com"), e.admin, clientconfig.Default())
		body := []byte(url.Values{"grant_type": {"refresh_token"}, "client_id": {chatGPTApp}}.Encode())
		assert.Equal(t, body, again.Token(t.Context(), tokenFormType, "", body))
		// 첫 GET은 이 패키지가 만든 클라이언트인지, 둘째 GET은 문서와 같은지 본다
		assert.Equal(t, []string{"GET " + chatGPTApp, "GET " + chatGPTApp, "PUT " + chatGPTApp}, e.hydra.took())
		requireAuthMethod(t, e.hydra.clients[chatGPTApp], "none")
	})
}

// requireAuthMethod는 stored의 인증 방식이 want이고, jwks_uri와 서명 알고리즘이 private_key_jwt일 때만 있는지 검사한다.
func requireAuthMethod(t *testing.T, stored map[string]any, want string) {
	t.Helper()
	require.Equal(t, want, stored["token_endpoint_auth_method"])
	_, hasKeys := stored["jwks_uri"]
	_, hasAlg := stored["token_endpoint_auth_signing_alg"]
	require.Equal(t, want == "private_key_jwt", hasKeys)
	require.Equal(t, want == "private_key_jwt", hasAlg)
}
