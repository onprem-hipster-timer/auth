package clientid

import (
	"cmp"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/keyset"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
)

// 토큰 엔드포인트 인증 방식(Auth.Method).
const (
	AuthNone          = "none"
	AuthPrivateKeyJWT = "private_key_jwt"
)

// jwks_uri의 키 집합에서 읽는 키의 상한과 RSA 모듈러스 길이(keyset).
const (
	MaxKeys    = keyset.MaxKeys
	MinRSABits = keyset.MinRSABits
	MaxRSABits = keyset.MaxRSABits
)

// secretAuthMethods는 공유 비밀을 쓰는 토큰 엔드포인트 인증 방식이다.
var secretAuthMethods = []string{"client_secret_basic", "client_secret_post", "client_secret_jwt"}

// auth는 문서가 정한 토큰 엔드포인트 인증이다. private_key_jwt이면 jwks_uri가 있어야 하고, 키를 가져올 수 있는
// 주소(urlshape.CheckKeysURI)여야 한다. 키는 가져온 뒤 확인하고(keyset.Parse), 서명
// 알고리즘은 Hydra가 확인한다.
func (m members) auth() (Auth, error) {
	if err := m.checkAuthFields(); err != nil {
		return Auth{}, err
	}
	method, err := m.authMethod()
	if err != nil || method == AuthNone {
		return Auth{Method: method}, err
	}
	auth := Auth{Method: method}
	if auth.KeysURI, err = m.text("jwks_uri"); err != nil {
		return Auth{}, err
	}
	if err := urlshape.CheckKeysURI(auth.KeysURI); err != nil {
		return Auth{}, fmt.Errorf("jwks_uri: %w", err)
	}
	_, err = m.value("token_endpoint_auth_signing_alg", &auth.SigningAlg)
	return auth, err
}

// checkAuthFields는 인증 방식과 상관없이 비밀 값 필드가 없고, jwks_uri와 jwks의 JSON 타입이 맞으며, 둘이 함께 있지 않은지 확인한다.
func (m members) checkAuthFields() error {
	for _, name := range []string{"client_secret", "client_secret_expires_at"} {
		if _, ok := m[name]; ok {
			return fmt.Errorf("%s가 있음", name)
		}
	}
	hasURI, uriErr := m.value("jwks_uri", new(string))
	hasKeys, keysErr := m.value("jwks", new(map[string]jsontext.Value))
	if err := cmp.Or(uriErr, keysErr); err != nil {
		return err
	}
	if hasKeys && hasURI {
		return errors.New("jwks와 jwks_uri가 함께 있음")
	}
	return nil
}

// authMethod는 문서가 쓰는 토큰 엔드포인트 인증 방식이다. token_endpoint_auth_method가 있으면 그 값이고, 없으면
// token_endpoint_auth_methods_supported에서 private_key_jwt, none 순서로 먼저 있는 것이며, 둘 다 없으면 none이다. 둘이 함께
// 있으면 token_endpoint_auth_method가 token_endpoint_auth_methods_supported 안에 있어야 한다. 공유 비밀을 쓰는 방식은 어느
// 쪽에도 없어야 한다.
func (m members) authMethod() (string, error) {
	method := AuthNone
	supported, hasSupported, listErr := m.list("token_endpoint_auth_methods_supported")
	hasMethod, methodErr := m.value("token_endpoint_auth_method", &method)
	if err := cmp.Or(listErr, methodErr); err != nil {
		return "", err
	}
	if !hasSupported {
		supported = []string{method}
	}
	candidates := supported
	if hasMethod {
		candidates = []string{method}
	}
	switch {
	case slices.ContainsFunc(supported, isSecretAuthMethod):
		return "", errors.New("공유 비밀을 쓰는 토큰 엔드포인트 인증 방식이 있음")
	case hasMethod && !slices.Contains(supported, method):
		return "", errors.New("token_endpoint_auth_method가 token_endpoint_auth_methods_supported에 없음")
	case slices.Contains(candidates, AuthPrivateKeyJWT):
		return AuthPrivateKeyJWT, nil
	case slices.Contains(candidates, AuthNone):
		return AuthNone, nil
	}
	return "", errors.New("받는 토큰 엔드포인트 인증 방식이 없음")
}

func isSecretAuthMethod(method string) bool { return slices.Contains(secretAuthMethods, method) }
