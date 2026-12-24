package clientid_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

const (
	methodField    = "token_endpoint_auth_method"
	supportedField = "token_endpoint_auth_methods_supported"
)

// acceptedAuth와 refusedAuth는 토큰 엔드포인트 인증 방식 필드의 조합이다. 값이 nil인 필드는 문서에 없다. want는 쓰는 방식이다.
var (
	acceptedAuth = []struct {
		name              string
		method, supported any
		want              string
	}{
		{"둘 다 없음", nil, nil, "none"},
		{"token_endpoint_auth_method만 none", "none", nil, "none"},
		{"token_endpoint_auth_methods_supported만 none 하나", nil, []string{"none"}, "none"},
		{"둘 다 none", "none", []string{"none"}, "none"},
		{"none과 모르는 방식을 지원", nil, []string{"tls_client_auth", "none"}, "none"},
		{"token_endpoint_auth_method만 private_key_jwt", "private_key_jwt", nil, "private_key_jwt"},
		{"token_endpoint_auth_methods_supported만 private_key_jwt", nil, []string{"private_key_jwt"}, "private_key_jwt"},
		{"token_endpoint_auth_methods_supported만 none과 private_key_jwt", nil, []string{"none", "private_key_jwt"}, "private_key_jwt"},
		{"private_key_jwt를 고르고 none도 지원", "private_key_jwt", []string{"none", "private_key_jwt"}, "private_key_jwt"},
		{"none을 고르고 private_key_jwt도 지원", "none", []string{"none", "private_key_jwt"}, "none"},
	}
	refusedAuth = []struct {
		name              string
		method, supported any
	}{
		{"token_endpoint_auth_method만 빈 문자열", "", nil},
		{"token_endpoint_auth_method만 None", "None", nil},
		{"token_endpoint_auth_methods_supported만 빈 배열", nil, []string{}},
		{"token_endpoint_auth_methods_supported만 모르는 방식", nil, []string{"tls_client_auth"}},
		{"none을 고르고 private_key_jwt만 지원", "none", []string{"private_key_jwt"}},
		{"token_endpoint_auth_methods_supported에 없는 방식을 고름", "private_key_jwt", []string{"none"}},
		{"none과 client_secret_basic을 지원", nil, []string{"none", "client_secret_basic"}},
		{"private_key_jwt와 client_secret_post를 지원", nil, []string{"private_key_jwt", "client_secret_post"}},
		{"none과 client_secret_post를 지원하고 client_secret_post를 고름", "client_secret_post",
			[]string{"none", "client_secret_post"}},
		{"none과 client_secret_jwt를 지원", nil, []string{"client_secret_jwt", "none"}},
		{"모르는 방식을 고르고 none도 지원", "tls_client_auth", []string{"none", "tls_client_auth"}},
		{"none을 지원하고 client_secret_basic을 고름", "client_secret_basic", []string{"none"}},
	}
)

const keysURI = "https://app.example.com/jwks.json"

func TestParseAuthMethod(t *testing.T) {
	for _, a := range acceptedAuth {
		t.Run("인증 방식이 "+a.name+"인 문서는 "+a.want+" 클라이언트다", func(t *testing.T) {
			client, err := parse(t, map[string]any{methodField: a.method, supportedField: a.supported, "jwks_uri": keysURI})
			require.NoError(t, err)
			assert.Equal(t, a.want, client.Auth.Method)
		})
	}
	for _, r := range refusedAuth {
		t.Run("인증 방식이 "+r.name+"인 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{methodField: r.method, supportedField: r.supported, "jwks_uri": keysURI})
			requireInvalid(t, err)
		})
	}
}

func TestParseKeysURI(t *testing.T) {
	const algField = "token_endpoint_auth_signing_alg"
	t.Run("private_key_jwt 문서의 jwks_uri와 서명 알고리즘을 읽는다", func(t *testing.T) {
		client, err := parse(t, map[string]any{methodField: "private_key_jwt", "jwks_uri": keysURI, algField: "ES256"})
		require.NoError(t, err)
		assert.Equal(t, clientid.Auth{Method: "private_key_jwt", SigningAlg: "ES256", KeysURI: keysURI}, client.Auth)
	})
	t.Run("private_key_jwt 문서의 jwks_uri에는 쿼리와 포트가 있어도 된다", func(t *testing.T) {
		const uri = "https://keys.vendor.example.com:8443/jwks?tenant=abc"
		client, err := parse(t, map[string]any{methodField: "private_key_jwt", "jwks_uri": uri})
		require.NoError(t, err)
		assert.Equal(t, uri, client.Auth.KeysURI)
	})
	t.Run("none 문서의 jwks_uri와 서명 알고리즘은 쓰지 않는다", func(t *testing.T) {
		client, err := parse(t, map[string]any{methodField: "none", "jwks_uri": "http://127.0.0.1/", algField: "RS256"})
		require.NoError(t, err)
		assert.Equal(t, clientid.Auth{Method: "none"}, client.Auth)
	})
	jwks := map[string]any{"keys": []any{}}
	for name, changes := range map[string]map[string]any{
		"jwks와 jwks_uri가 함께 있는":            {"jwks": jwks, "jwks_uri": keysURI},
		"private_key_jwt인데 jwks_uri가 없는":   {methodField: "private_key_jwt"},
		"private_key_jwt인데 jwks만 있는":       {methodField: "private_key_jwt", "jwks": jwks},
		"서명 알고리즘이 문자열이 아닌 private_key_jwt": {methodField: "private_key_jwt", "jwks_uri": keysURI, algField: 1},
	} {
		t.Run(name+" 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, changes)
			requireInvalid(t, err)
		})
	}
	for _, uri := range []string{"", "http://app.example.com/jwks.json", "https://127.0.0.1/jwks.json", "https://[::1]/jwks.json",
		"https://localhost/jwks.json", "https://user@app.example.com/jwks.json"} {
		t.Run("private_key_jwt 문서의 jwks_uri가 "+uri+"이면 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{methodField: "private_key_jwt", "jwks_uri": uri})
			requireInvalid(t, err)
		})
	}
}
