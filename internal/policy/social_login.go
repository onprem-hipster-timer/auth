package policy

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"mime"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// 소셜 로그인(method=oidc) 제출을 받는 경로. 처음 쓰는 소셜 계정이면 로그인 제출도 가입으로 이어진다.
var oidcSubmitPaths = map[string]bool{
	layout.RegistrationSubmitPath: true,
	layout.LoginSubmitPath:        true,
}

const formMediaType = "application/x-www-form-urlencoded"

// withoutOIDCEmail은 소셜 로그인 제출이면 traits.email을 뺀 본문을, 아니면 본문 그대로 돌려준다.
// 본문을 읽을 수 없으면 ok가 false다. 소셜 계정의 이메일은 제공자가 준 값만 쓴다.
// 다시 쓴 본문은 키 순서와 서식이 원래 본문과 다를 수 있다.
//
//   - 폼(미디어 타입 application/x-www-form-urlencoded): UTF-8이 아니거나 url.ParseQuery로 읽을 수 없거나
//     method 필드가 둘 이상이면 읽을 수 없다. method가 oidc 하나면 traits.email 필드(대소문자 구분)를 빼고 다시 인코딩한다
//   - 그 밖의 Content-Type은 JSON으로 읽는다. JSON 값 하나가 아니거나 UTF-8이 아니거나 어느 객체에서든 키가
//     겹치면(대소문자 구분 없이) 읽을 수 없다. 최상위 객체의 method(키는 대소문자 구분 없이)가 "oidc"면
//     traits 객체에서 email 키(대소문자 구분 없이)를 빼고, traits가 객체가 아니면 traits를 통째로 뺀다
func withoutOIDCEmail(contentType string, body []byte) (out []byte, ok bool) {
	if media, _, _ := mime.ParseMediaType(contentType); media == formMediaType {
		return formWithoutOIDCEmail(body)
	}
	return jsonWithoutOIDCEmail(body)
}

func formWithoutOIDCEmail(body []byte) ([]byte, bool) {
	if !utf8.Valid(body) {
		return nil, false
	}
	values, err := url.ParseQuery(string(body))
	if err != nil || len(values["method"]) > 1 {
		return nil, false
	}
	if values.Get("method") != "oidc" {
		return body, true
	}
	values.Del("traits.email")
	return []byte(values.Encode()), true
}

func jsonWithoutOIDCEmail(body []byte) ([]byte, bool) {
	// encoding/json/v2는 겹친 키(대소문자까지 같은), 잘못된 UTF-8, 뒤에 이어지는 값을 받지 않는다
	var data any
	if err := json.Unmarshal(body, &data); err != nil || hasCaseInsensitiveDuplicate(data) {
		return nil, false
	}
	top, isObject := data.(map[string]any)
	if !isObject {
		return body, true
	}
	var method any
	for key, value := range top {
		if strings.ToLower(key) == "method" {
			method = value
		}
	}
	if method != "oidc" {
		return body, true
	}

	// 값은 원래 표기(jsontext.Value)대로 다시 쓴다
	var members map[string]jsontext.Value
	if err := json.Unmarshal(body, &members); err != nil {
		return nil, false
	}
	for key, value := range members {
		if strings.ToLower(key) != traitsField {
			continue
		}
		var traits map[string]jsontext.Value
		if value.Kind() != '{' || json.Unmarshal(value, &traits) != nil {
			delete(members, key)
			continue
		}
		for name := range traits {
			if strings.ToLower(name) == emailField {
				delete(traits, name)
			}
		}
		rewritten, err := json.Marshal(traits, json.Deterministic(true))
		if err != nil {
			return nil, false
		}
		members[key] = rewritten
	}
	out, err := json.Marshal(members, json.Deterministic(true))
	if err != nil {
		return nil, false
	}
	return out, true
}

// hasCaseInsensitiveDuplicate는 어느 객체에서든 대소문자만 다른 키가 겹치는지 답한다.
func hasCaseInsensitiveDuplicate(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		seen := map[string]bool{}
		for key, item := range v {
			if seen[strings.ToLower(key)] || hasCaseInsensitiveDuplicate(item) {
				return true
			}
			seen[strings.ToLower(key)] = true
		}
	case []any:
		for _, item := range v {
			if hasCaseInsensitiveDuplicate(item) {
				return true
			}
		}
	}
	return false
}
