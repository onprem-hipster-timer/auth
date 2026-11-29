package policy

import (
	"crypto/sha256"
	"encoding/hex"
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

// 본문에서 읽는 필드 이름.
const (
	traitsField = "traits"
	emailField  = "email"
	handleField = "handle"
)

// mediaType은 Content-Type의 미디어 타입(소문자, 앞뒤 공백 없이)이다. 매개변수는 읽을 수 없어도 보지 않는다.
func mediaType(contentType string) string {
	media, _, _ := mime.ParseMediaType(contentType)
	return media
}

// decodeJSON은 UTF-8 본문을 JSON 값 하나로 읽는다. 짝 없는 서로게이트 이스케이프(\ud800 등)는 U+FFFD로 읽는다.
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
			if len(list) > 1 || seen[key] || key == traitsField {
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
			_, traitsObject := value.(map[string]any)
			if strings.Contains(key, ".") || strings.ToLower(key) == traitsField && !traitsObject {
				return false
			}
		}
		return true
	}
	return false
}

// 로그인 식별자의 키 (password_identifier는 이전 이름).
var loginIdentifierKeys = []string{"identifier", "password_identifier"}

var fold = cases.Fold()

// identifierRefused는 읽을 수 있는 본문(readableBody)의 식별자가 ASCII 밖의 문자를 담은 문자열인지 답한다.
// 식별자가 없거나 둘 이상이거나 문자열이 아니면 거절하지 않는다.
func identifierRefused(submitPath, contentType string, body []byte) bool {
	found, _ := submittedIdentifiers(submitPath, contentType, body)
	if len(found) != 1 {
		return false
	}
	identifier, isString := found[0].(string)
	return isString && !isASCII(identifier)
}

// submittedIdentifiers는 읽을 수 있는 본문(readableBody)에서 식별자 자리에 있는 값들이다. 식별자를 받는 제출 경로가 아니면
// ok가 false다.
//
// 식별자는 로그인은 identifier·password_identifier, 가입은 traits.email, 인증·복구는 email이다. 키는 대소문자 구분 없이 찾고,
// JSON 로그인 식별자의 키는 Unicode 대소문자 접기(cases.Fold)로 비교한다. 폼의 키는 점으로 이은 경로(traits.email)다.
func submittedIdentifiers(submitPath, contentType string, body []byte) (found []any, ok bool) {
	var path []string
	switch submitPath {
	case layout.LoginSubmitPath:
	case layout.RegistrationSubmitPath:
		path = []string{traitsField, emailField}
	case layout.VerificationSubmitPath, layout.RecoverySubmitPath:
		path = []string{emailField}
	default:
		return nil, false
	}
	if path != nil {
		return submittedValues(contentType, body, path), true
	}
	if mediaType(contentType) == formMediaType {
		values, _ := url.ParseQuery(string(body))
		for key, list := range values {
			if slices.Contains(loginIdentifierKeys, strings.ToLower(key)) {
				for _, v := range list {
					found = append(found, v)
				}
			}
		}
		return found, true
	}
	data, _ := decodeJSON(body)
	top, _ := data.(map[string]any)
	for key, value := range top {
		if slices.Contains(loginIdentifierKeys, fold.String(key)) {
			found = append(found, value)
		}
	}
	return found, true
}

// submittedValues는 읽을 수 있는 본문(readableBody)에서 path에 있는 값들이다. 키는 대소문자 구분 없이 찾는다.
// 폼의 키는 점으로 이은 경로(traits.email)다.
func submittedValues(contentType string, body []byte, path []string) []any {
	var found []any
	if mediaType(contentType) == formMediaType {
		values, _ := url.ParseQuery(string(body))
		for key, list := range values {
			if strings.ToLower(key) == strings.Join(path, ".") {
				for _, v := range list {
					found = append(found, v)
				}
			}
		}
		return found
	}
	data, _ := decodeJSON(body)
	found = []any{data}
	for _, name := range path {
		var next []any
		for _, value := range found {
			object, _ := value.(map[string]any)
			for key, item := range object {
				if strings.ToLower(key) == name {
					next = append(next, item)
				}
			}
		}
		found = next
	}
	return found
}

// identifierKey는 같은 IP·제출 경로·식별자로 세는 한도의 키다. 식별자가 없거나 null이면 세지 않는다(ok가 false).
// 문자열 식별자는 normalizeIdentifier로 맞추고, 둘 이상인 식별자와 문자열이 아닌 식별자는 IP·경로마다 한 칸으로 센다.
// 키에는 식별자 대신 SHA-256 해시를 둔다.
func identifierKey(r *request, body []byte) (string, bool) {
	found, ok := submittedIdentifiers(r.submitPath, r.contentType, body)
	if !ok || len(found) == 0 || len(found) == 1 && found[0] == nil {
		return "", false
	}
	normalized := ""
	if identifier, isString := found[0].(string); len(found) == 1 && isString {
		normalized = normalizeIdentifier(identifier)
	}
	digest := sha256.Sum256([]byte(r.submitPath + "\n" + normalized))
	return r.method + " " + r.clientIP + " identifier " + hex.EncodeToString(digest[:]), true
}

// normalizeIdentifier는 Kratos가 같은 식별자로 찾는 표기를 같은 값으로 맞춘다. Kratos는 식별자를
// strings.ToLower(strings.TrimSpace(v))로 찾고, 식별자는 ASCII 문자만 받으므로(identifierRefused) 앞뒤의 ASCII 공백
// (\t \n \v \f \r, 스페이스)을 떼고 소문자로 바꾸면 같다.
func normalizeIdentifier(value string) string {
	return strings.ToLower(strings.Trim(value, " \t\n\v\f\r"))
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

const invalidIdentifierJSON = `{"error":{"id":"invalid_identifier","code":400,"status":"Bad Request",` +
	`"reason":"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}}`
