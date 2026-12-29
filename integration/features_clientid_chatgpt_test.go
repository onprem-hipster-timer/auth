//go:build integration

package integration

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEnvoyWithFeaturesHydraClientIDMetadataChatGPTApp(t *testing.T) {
	const redirectURI = "https://chatgpt.com/connector/oauth/app-1"
	c := &metadataClient{id: "https://chatgpt.com/oauth/app-1/client.json", host: "chatgpt.com"}
	c.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"client_id":"`+c.id+`","client_name":"ChatGPT","redirect_uris":["`+redirectURI+`"],`+
			`"grant_types":["authorization_code","refresh_token"],"response_types":["code"],`+
			`"token_endpoint_auth_method":"private_key_jwt","token_endpoint_auth_methods_supported":["none","private_key_jwt"],`+
			`"token_endpoint_auth_signing_alg":"RS256","jwks_uri":"https://chatgpt.com/oauth/jwks.json"}`)
	}))
	t.Cleanup(c.server.Close)
	startClientIDPolicy(t, c)
	_, subject := newNamedMember(t, "회원")

	t.Run("none도 지원하는 ChatGPT 앱별 문서의 클라이언트는 client_assertion 없이 토큰을 받고 갱신한다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, redirectURI)
		a.exchangeAndRefresh(t, codeOf(t, a.location(t, newBrowser(t), subject), redirectURI))
	})
}
