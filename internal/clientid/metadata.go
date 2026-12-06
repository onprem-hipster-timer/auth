package clientid

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 문서 값의 상한.
const (
	MaxRedirectURIs      = 20
	MaxRedirectURILength = 2048
	MaxClientNameLength  = 100
)

// grantTypes는 Client.GrantTypes에 남기는 grant type이다.
var grantTypes = []string{"authorization_code", "refresh_token"}

// secretAuthMethods는 공유 비밀을 쓰는 토큰 엔드포인트 인증 방식이다.
var secretAuthMethods = []string{"client_secret_basic", "client_secret_post", "client_secret_jwt"}

// unusedStrings와 unusedObjects는 읽지 않지만 JSON 타입을 확인하는 필드다.
var (
	unusedStrings = []string{"jwks_uri", "logo_uri", "client_uri", "policy_uri", "tos_uri"}
	unusedObjects = []string{"jwks"}
)

// Parse는 clientID 주소에서 가져온 문서 body를 Client로 읽는다. 받지 않는 문서이면 *Error이고, client_id가 clientID와
// 글자 그대로 같지 않으면 ReasonClientIDMismatch, 그 밖에는 ReasonInvalidDocument다.
//
//   - body는 JSON 객체이고, 아래에 적은 필드는 값이 null이 아니며 정해진 JSON 타입이다. 다른 필드는 읽지 않는다.
//   - client_secret, client_secret_expires_at이 없고, jwks와 jwks_uri가 함께 있지 않다.
//   - 공개 클라이언트로 쓸 수 있다(checkAuthMethod).
//   - grant_types는 authorization_code를 담고(없으면 authorization_code 하나로 본다), response_types는 code를
//     담는다(없으면 code 하나로 본다).
//   - client_name은 없거나 받는 이름이다(members.name).
//   - redirect_uris는 1~MaxRedirectURIs개이고 겹치지 않으며, 항목마다 checkRedirectURI를 통과한다.
func Parse(clientID string, body []byte) (Client, error) {
	var m members
	if err := json.Unmarshal(body, &m); err != nil || m == nil {
		return Client{}, fail(ReasonInvalidDocument, false, errors.Join(errors.New("문서가 JSON 객체가 아님"), err))
	}
	id, err := m.text("client_id")
	if err != nil {
		return Client{}, fail(ReasonInvalidDocument, false, err)
	}
	if id != clientID {
		return Client{}, fail(ReasonClientIDMismatch, false, fmt.Errorf("client_id %q", id))
	}
	client, err := m.client()
	if err != nil {
		return Client{}, fail(ReasonInvalidDocument, false, err)
	}
	client.ID = id
	return client, nil
}

// client는 client_id 밖의 필드를 확인해 읽은 Client다.
func (m members) client() (Client, error) {
	if err := m.checkUnused(); err != nil {
		return Client{}, err
	}
	if err := m.checkAuthMethod(); err != nil {
		return Client{}, err
	}
	grants, err := m.grantTypes()
	if err != nil {
		return Client{}, err
	}
	if err := m.checkResponseTypes(); err != nil {
		return Client{}, err
	}
	name, err := m.name()
	if err != nil {
		return Client{}, err
	}
	uris, err := m.redirectURIs()
	if err != nil {
		return Client{}, err
	}
	return Client{Name: name, GrantTypes: grants, RedirectURIs: uris}, nil
}

// checkUnused는 쓰지 않는 필드의 JSON 타입과 함께 쓸 수 없는 필드를 확인한다.
func (m members) checkUnused() error {
	for _, name := range []string{"client_secret", "client_secret_expires_at"} {
		if _, ok := m[name]; ok {
			return fmt.Errorf("%s가 있음", name)
		}
	}
	for _, name := range unusedStrings {
		if _, err := m.value(name, new(string)); err != nil {
			return err
		}
	}
	for _, name := range unusedObjects {
		if _, err := m.value(name, new(map[string]jsontext.Value)); err != nil {
			return err
		}
	}
	_, jwks := m["jwks"]
	if _, jwksURI := m["jwks_uri"]; jwks && jwksURI {
		return errors.New("jwks와 jwks_uri가 함께 있음")
	}
	return nil
}

// checkAuthMethod는 문서가 공개 클라이언트를 허용하면 nil이다. token_endpoint_auth_methods_supported가 있으면 none을
// 담아야 하고, 없으면 token_endpoint_auth_method가 none이어야 한다. 둘 다 없으면 none으로 본다. 둘이 함께 있으면
// token_endpoint_auth_method가 token_endpoint_auth_methods_supported 안에 있어야 한다. 공유 비밀을 쓰는 방식은 어느
// 쪽에도 없어야 한다.
func (m members) checkAuthMethod() error {
	supported, hasSupported, err := m.list("token_endpoint_auth_methods_supported")
	if err != nil {
		return err
	}
	var method string
	hasMethod, err := m.value("token_endpoint_auth_method", &method)
	if err != nil {
		return err
	}
	switch {
	case slices.ContainsFunc(append(slices.Clone(supported), method), isSecretAuthMethod):
		return errors.New("공유 비밀을 쓰는 토큰 엔드포인트 인증 방식이 있음")
	case hasSupported && !slices.Contains(supported, "none"):
		return errors.New("token_endpoint_auth_methods_supported에 none이 없음")
	case hasSupported && hasMethod && !slices.Contains(supported, method):
		return errors.New("token_endpoint_auth_method가 token_endpoint_auth_methods_supported에 없음")
	case !hasSupported && hasMethod && method != "none":
		return errors.New("token_endpoint_auth_method가 none이 아님")
	}
	return nil
}

func isSecretAuthMethod(method string) bool { return slices.Contains(secretAuthMethods, method) }

// grantTypes는 grant_types 중 grantTypes에 있는 것이다. grant_types가 없으면 authorization_code 하나로 본다.
func (m members) grantTypes() ([]string, error) {
	declared, ok, err := m.list("grant_types")
	if err != nil {
		return nil, err
	}
	if !ok {
		declared = grantTypes[:1]
	}
	if !slices.Contains(declared, grantTypes[0]) {
		return nil, errors.New("grant_types에 authorization_code가 없음")
	}
	var out []string
	for _, g := range grantTypes {
		if slices.Contains(declared, g) {
			out = append(out, g)
		}
	}
	return out, nil
}

// checkResponseTypes는 response_types가 없거나 code를 담으면 nil이다.
func (m members) checkResponseTypes() error {
	declared, ok, err := m.list("response_types")
	if err != nil || !ok {
		return err
	}
	if !slices.Contains(declared, "code") {
		return errors.New("response_types에 code가 없음")
	}
	return nil
}

// name은 앞뒤 공백을 뺀 client_name이다. client_name이 없으면 빈 문자열이다. 값은 UTF-8이고, 제어 문자(Cc), 서식
// 문자(Cf), 줄 구분자(Zl), 문단 구분자(Zp)가 없으며, 앞뒤 공백을 빼고 1~MaxClientNameLength자여야 한다.
func (m members) name() (string, error) {
	var name string
	if _, err := m.value("client_name", &name); err != nil {
		return "", err
	}
	if _, ok := m["client_name"]; !ok {
		return "", nil
	}
	if !utf8.ValidString(name) || strings.ContainsFunc(name, isHiddenRune) {
		return "", errors.New("client_name에 받지 않는 글자가 있음")
	}
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > MaxClientNameLength {
		return "", fmt.Errorf("client_name이 %d자임", n)
	}
	return name, nil
}

func isHiddenRune(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

// redirectURIs는 redirect_uris의 항목과 각 항목이 루프백 http 주소인지다.
func (m members) redirectURIs() ([]RedirectURI, error) {
	raw, ok, err := m.list("redirect_uris")
	if err != nil {
		return nil, err
	}
	if !ok || len(raw) == 0 || len(raw) > MaxRedirectURIs {
		return nil, fmt.Errorf("redirect_uris가 %d개임", len(raw))
	}
	uris := make([]RedirectURI, len(raw))
	for i, uri := range raw {
		if slices.Contains(raw[:i], uri) {
			return nil, fmt.Errorf("redirect_uris에 %q가 겹침", uri)
		}
		loopback, err := checkRedirectURI(uri)
		if err != nil {
			return nil, err
		}
		uris[i] = RedirectURI{URI: uri, Loopback: loopback}
	}
	return uris, nil
}
