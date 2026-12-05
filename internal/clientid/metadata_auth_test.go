package clientid_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	methodField    = "token_endpoint_auth_method"
	supportedField = "token_endpoint_auth_methods_supported"
)

// authCases는 토큰 엔드포인트 인증 방식 필드의 조합이다. 값이 nil인 필드는 문서에 없다.
var (
	acceptedAuth = []struct {
		name              string
		method, supported any
	}{
		{"token_endpoint_auth_method만 none", "none", nil},
		{"token_endpoint_auth_methods_supported만 none 하나", nil, []string{"none"}},
		{"token_endpoint_auth_methods_supported만 none과 private_key_jwt", nil, []string{"private_key_jwt", "none"}},
		{"둘 다 none", "none", []string{"none"}},
		{"private_key_jwt를 고르고 none도 지원", "private_key_jwt", []string{"none", "private_key_jwt"}},
	}
	refusedAuth = []struct {
		name              string
		method, supported any
	}{
		{"둘 다 없음", nil, nil},
		{"token_endpoint_auth_method만 빈 문자열", "", nil},
		{"token_endpoint_auth_method만 None", "None", nil},
		{"token_endpoint_auth_method만 private_key_jwt", "private_key_jwt", nil},
		{"token_endpoint_auth_methods_supported만 빈 배열", nil, []string{}},
		{"token_endpoint_auth_methods_supported만 private_key_jwt", "none", []string{"private_key_jwt"}},
		{"token_endpoint_auth_methods_supported에 없는 방식을 고름", "private_key_jwt", []string{"none"}},
		{"none과 client_secret_basic을 지원", nil, []string{"none", "client_secret_basic"}},
		{"none과 client_secret_post를 지원하고 client_secret_post를 고름", "client_secret_post",
			[]string{"none", "client_secret_post"}},
		{"none과 client_secret_jwt를 지원", nil, []string{"client_secret_jwt", "none"}},
		{"none을 지원하고 client_secret_basic을 고름", "client_secret_basic", []string{"none"}},
	}
)

func TestParseAuthMethod(t *testing.T) {
	for _, a := range acceptedAuth {
		t.Run("인증 방식이 "+a.name+"인 문서는 받는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{methodField: a.method, supportedField: a.supported})
			assert.NoError(t, err)
		})
	}
	for _, r := range refusedAuth {
		t.Run("인증 방식이 "+r.name+"인 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{methodField: r.method, supportedField: r.supported})
			requireInvalid(t, err)
		})
	}
}

func TestParseKeys(t *testing.T) {
	jwks := map[string]any{"keys": []any{}}
	jwksURI := "https://app.example.com/jwks.json"
	t.Run("jwks만 있는 문서는 받는다", func(t *testing.T) {
		_, err := parse(t, map[string]any{"jwks": jwks})
		assert.NoError(t, err)
	})
	t.Run("jwks_uri만 있는 문서는 받는다", func(t *testing.T) {
		_, err := parse(t, map[string]any{"jwks_uri": jwksURI})
		assert.NoError(t, err)
	})
	t.Run("jwks와 jwks_uri가 함께 있는 문서는 받지 않는다", func(t *testing.T) {
		_, err := parse(t, map[string]any{"jwks": jwks, "jwks_uri": jwksURI})
		requireInvalid(t, err)
	})
}
