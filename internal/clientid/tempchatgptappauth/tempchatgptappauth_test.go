package tempchatgptappauth_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/tempchatgptappauth"
)

const (
	appID = "https://chatgpt.com/oauth/app-1/client.json"
	both  = `{"token_endpoint_auth_method":"private_key_jwt","token_endpoint_auth_methods_supported":["none","private_key_jwt"]}`
)

// documented는 문서대로 읽은 인증 방식이다.
var documented = clientid.Auth{Method: "private_key_jwt", SigningAlg: "RS256", KeysURI: "https://chatgpt.com/oauth/jwks.json"}

func TestAuth(t *testing.T) {
	for _, id := range []string{appID, "https://chatgpt.com/oauth/rI_Od-p2/client.json"} {
		t.Run(id+"의 문서가 none을 지원하면 키 없는 none이다", func(t *testing.T) {
			assert.Equal(t, clientid.Auth{Method: "none"}, tempchatgptappauth.Auth(id, []byte(both), documented))
		})
	}
	for name, body := range map[string]string{
		"private_key_jwt만 지원하면": `{"token_endpoint_auth_methods_supported":["private_key_jwt"]}`,
		"지원하는 방식을 적지 않으면":       `{"token_endpoint_auth_method":"private_key_jwt"}`,
	} {
		t.Run("앱별 문서가 "+name+" 문서대로 읽은 방식 그대로다", func(t *testing.T) {
			assert.Equal(t, documented, tempchatgptappauth.Auth(appID, []byte(body), documented))
		})
	}
	for _, id := range []string{
		"https://chatgpt.com/oauth/client.json",
		"https://chatgpt.com/oauth//client.json",
		"https://chatgpt.com/oauth/a/b/client.json",
		"https://chatgpt.com/oauth/app-1/client.json/",
		"https://chatgpt.com/oauth/app-1/client.json?a=1",
		"https://chatgpt.com/oauth/app-1/client.json#a",
		"https://chatgpt.com/oauth/a?b/client.json",
		"https://chatgpt.com/oauth/a#b/client.json",
		"https://chatgpt.com/oauth/app-1/clientXjson",
		"https://chatgpt.com/oauth/app-1/client.json\n",
		"https://chatgpt.com/x/oauth/app-1/client.json",
		"https://chatgpt.com:443/oauth/app-1/client.json",
		"https://chatgpt.com.example.com/oauth/app-1/client.json",
		"https://app.chatgpt.com/oauth/app-1/client.json",
		"https://chatgptXcom/oauth/app-1/client.json",
		"https://ChatGPT.com/oauth/app-1/client.json",
		"https://app.example.com/oauth/app-1/client.json",
		"http://chatgpt.com/oauth/app-1/client.json",
	} {
		t.Run(id+"는 문서가 none을 지원해도 문서대로 읽은 방식 그대로다", func(t *testing.T) {
			assert.Equal(t, documented, tempchatgptappauth.Auth(id, []byte(both), documented))
		})
	}
}
