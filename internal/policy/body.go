package policy

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"mime"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/cases"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

const jsonMediaType = "application/json"

// mediaType은 Content-Type의 미디어 타입(소문자, 앞뒤 공백 없이)이다. 매개변수는 읽을 수 없어도 보지 않는다
func mediaType(contentType string) string {
	media, _, _ := mime.ParseMediaType(contentType)
	return media
}

// decodeJSON은 UTF-8 본문을 JSON 값 하나로 읽는다. 짝 없는 서로게이트 이스케이프(\ud800 등)는 U+FFFD로 읽는다
func decodeJSON(body []byte) (any, bool) {
	var data any
	if !utf8.Valid(body) || json.Unmarshal(body, &data, jsontext.AllowInvalidUTF8(true)) != nil {
		return nil, false
	}
	return data, true
}

// readableBody는 본문이 policy가 값을 읽는 표현인지 답한다.
//
//   - 미디어 타입은 application/json이나 application/x-www-form-urlencoded
//   - JSON: decodeJSON으로 읽히는 객체이고, 어느 객체에서든 키가 겹치지 않으며(대소문자 구분 없이), 최상위 키에 점이 없고,
//     traits(키는 대소문자 구분 없이)가 있으면 객체다. 수가 float64 범위를 넘으면 읽을 수 없다
//   - 폼: UTF-8이고 url.ParseQuery로 읽히며, 키가 겹치지 않고(대소문자 구분 없이), traits 필드(대소문자 구분 없이)가 없다
func readableBody(contentType string, body []byte) bool {
	switch mediaType(contentType) {
	case formMediaType:
		if !utf8.Valid(body) {
			return false
		}
		values, err := url.ParseQuery(string(body))
		if err != nil {
			return false
		}
		seen := map[string]bool{}
		for key, list := range values {
			key = strings.ToLower(key)
			if len(list) > 1 || seen[key] || key == "traits" {
				return false
			}
			seen[key] = true
		}
		return true
	case jsonMediaType:
		data, ok := decodeJSON(body)
		top, isObject := data.(map[string]any)
		if !ok || !isObject || hasCaseInsensitiveDuplicate(data) {
			return false
		}
		for key, value := range top {
			if _, traitsObject := value.(map[string]any); strings.Contains(key, ".") || strings.ToLower(key) == "traits" && !traitsObject {
				return false
			}
		}
		return true
	}
	return false
}

// 로그인 식별자의 키 (password_identifier는 이전 이름)
var loginIdentifierKeys = []string{"identifier", "password_identifier"}

var fold = cases.Fold()

// identifierRefused는 읽을 수 있는 본문(readableBody)의 식별자가 ASCII 밖의 문자를 담은 문자열인지 답한다.
// 식별자가 없거나 둘 이상이거나 문자열이 아니면 거절하지 않는다.
//
// 식별자는 로그인은 identifier·password_identifier, 가입은 traits.email, 인증·복구는 email이다. 키는 대소문자 구분 없이 찾고,
// JSON 로그인 식별자의 키는 Unicode 대소문자 접기(cases.Fold)로 비교한다. 폼의 키는 점으로 이은 경로(traits.email)다
func identifierRefused(submitPath, contentType string, body []byte) bool {
	var path []string
	switch submitPath {
	case layout.LoginSubmitPath:
	case layout.RegistrationSubmitPath:
		path = []string{"traits", "email"}
	case layout.VerificationSubmitPath, layout.RecoverySubmitPath:
		path = []string{"email"}
	default:
		return false
	}
	var found []any
	if mediaType(contentType) == formMediaType {
		values, _ := url.ParseQuery(string(body))
		for key, list := range values {
			key = strings.ToLower(key)
			if path == nil && slices.Contains(loginIdentifierKeys, key) || path != nil && key == strings.Join(path, ".") {
				for _, v := range list {
					found = append(found, v)
				}
			}
		}
	} else {
		data, _ := decodeJSON(body)
		top, _ := data.(map[string]any)
		if path == nil {
			for key, value := range top {
				if slices.Contains(loginIdentifierKeys, fold.String(key)) {
					found = append(found, value)
				}
			}
		} else if value, ok := valueIgnoringCase(data, path); ok {
			found = append(found, value)
		}
	}
	if len(found) != 1 {
		return false
	}
	identifier, isString := found[0].(string)
	return isString && !isASCII(identifier)
}

// valueIgnoringCase는 data에서 path의 값을 키의 대소문자 구분 없이 찾는다
func valueIgnoringCase(data any, path []string) (any, bool) {
	for _, name := range path {
		object, isObject := data.(map[string]any)
		if !isObject {
			return nil, false
		}
		var found bool
		for key, value := range object {
			if strings.ToLower(key) == name {
				data, found = value, true
			}
		}
		if !found {
			return nil, false
		}
	}
	return data, true
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

const invalidIdentifierJSON = `{"error":{"id":"invalid_identifier","code":400,"status":"Bad Request","reason":"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}}`
