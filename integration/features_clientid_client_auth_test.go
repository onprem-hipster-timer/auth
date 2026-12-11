//go:build integration

package integration

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesHydraClientIDMetadataClientAuthentication(t *testing.T) {
	c := newMetadataClient(t, "client-auth.example.com", metadataCallback)
	startClientIDPolicy(t, c)
	_, subject := newNamedMember(t, "회원")
	key := newSigner(t, "client-key")
	assertion := key.token(t, map[string]any{
		"iss": c.id, "sub": c.id, "aud": testIssuer + "oauth2/token", "jti": "client-auth-1",
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	})

	for name, redeem := range map[string]func(form url.Values) reply{
		"본문에 client_secret을 담은": func(form url.Values) reply {
			form.Set("client_secret", "secret")
			return tokenRequest(t, form)
		},
		"Authorization: Basic 헤더를 보낸": func(form url.Values) reply {
			form.Del("client_id")
			header := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}
			header.Set("Authorization", "Basic "+basicCredentials(c.id, "secret"))
			return sendForm(t, header, form)
		},
		"client_assertion을 담은": func(form url.Values) reply {
			form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
			form.Set("client_assertion", assertion)
			return tokenRequest(t, form)
		},
	} {
		t.Run(name+" 인가 코드 토큰 요청은 invalid_client로 거절된다", func(t *testing.T) {
			a := newMetadataAuthorization(t, c.id, metadataCallback)
			code := codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback)
			resp := redeem(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.redirectURI},
				"client_id": {a.clientID}, "code_verifier": {a.verifier}})
			var body struct {
				Error string `json:"error"`
			}
			require.NoError(t, json.Unmarshal([]byte(resp.body), &body), "응답: %s", resp.body)
			require.Equal(t, "invalid_client", body.Error, "응답: %s", resp.body)
		})
	}
}

// basicCredentials는 RFC 6749 2.3.1절의 Basic 인증 값이다. id와 secret을 form 인코딩한 뒤 콜론으로 잇는다.
func basicCredentials(id, secret string) string {
	return base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(id) + ":" + url.QueryEscape(secret)))
}

// sendForm은 header를 붙여 토큰 엔드포인트에 form을 보낸 응답이다.
func sendForm(t *testing.T, header http.Header, form url.Values) reply {
	t.Helper()
	return send(t, "POST", "/oauth2/token", header, form.Encode())
}
