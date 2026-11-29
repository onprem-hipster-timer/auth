package policy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// 소셜 로그인(method=oidc) 제출을 받는 경로. 처음 쓰는 소셜 계정이면 로그인 제출도 가입으로 이어진다
var oidcSubmitPaths = map[string]bool{
	layout.RegistrationSubmitPath: true,
	layout.LoginSubmitPath:        true,
}

const formMediaType = "application/x-www-form-urlencoded"

// mediaType은 Content-Type의 ; 앞을 앞뒤 공백 없이 소문자로 돌려준다
func mediaType(contentType string) string {
	media, _, _ := strings.Cut(contentType, ";")
	return strings.ToLower(strings.TrimSpace(media))
}

// withoutOIDCEmail은 소셜 로그인 제출이면 traits.email을 뺀 본문을, 아니면 본문 그대로 돌려준다.
// 본문을 읽을 수 없으면 ok가 false다. 소셜 계정의 이메일은 제공자가 준 값만 쓴다.
//
//   - 폼(application/x-www-form-urlencoded): UTF-8이 아니거나 method 필드가 둘 이상이면 읽을 수 없다.
//     method가 oidc 하나면 traits.email 필드(대소문자 구분)를 빼고 다시 인코딩한다
//   - 그 밖의 Content-Type은 JSON으로 읽는다. JSON이 아니거나 UTF-8이 아니거나 어느 객체에서든 키가
//     겹치면(대소문자 구분 없이) 읽을 수 없다. 최상위 객체의 method(키는 대소문자 구분 없이)가 "oidc"면
//     traits 객체에서 email 키(대소문자 구분 없이)를 빼고, traits가 객체가 아니면 traits를 통째로 뺀다
func withoutOIDCEmail(contentType string, body []byte) (out []byte, ok bool) {
	if mediaType(contentType) == formMediaType {
		return formWithoutOIDCEmail(body)
	}
	return jsonWithoutOIDCEmail(body)
}

func formWithoutOIDCEmail(body []byte) ([]byte, bool) {
	if !utf8.Valid(body) {
		return nil, false
	}
	pairs := splitPairs(string(body))
	var methods []string
	for _, pair := range pairs {
		if pair[0] == "method" {
			methods = append(methods, pair[1])
		}
	}
	if len(methods) > 1 {
		return nil, false
	}
	if len(methods) == 0 || methods[0] != "oidc" {
		return body, true
	}
	var kept []string
	for _, pair := range pairs {
		if pair[0] != "traits.email" {
			kept = append(kept, url.QueryEscape(pair[0])+"="+url.QueryEscape(pair[1]))
		}
	}
	return []byte(strings.Join(kept, "&")), true
}

func jsonWithoutOIDCEmail(body []byte) ([]byte, bool) {
	if !utf8.Valid(body) {
		return nil, false
	}
	data, err := loadJSON(body)
	if err != nil {
		return nil, false
	}
	top, isObject := data.(jsonObject)
	if !isObject {
		return body, true
	}
	if method, _ := top.get("method").(string); method != "oidc" {
		return body, true
	}
	var kept jsonObject
	for _, m := range top {
		if strings.ToLower(m.key) == "traits" {
			traits, isObject := m.value.(jsonObject)
			if !isObject {
				continue
			}
			var rest jsonObject
			for _, t := range traits {
				if strings.ToLower(t.key) != "email" {
					rest = append(rest, t)
				}
			}
			m.value = rest
		}
		kept = append(kept, m)
	}
	var buf bytes.Buffer
	writeJSON(&buf, kept)
	return buf.Bytes(), true
}

// jsonObject는 키 순서를 지키는 JSON 객체다
type jsonObject []jsonMember

type jsonMember struct {
	key   string
	value any
}

// get은 키(대소문자 구분 없이)가 같은 첫 값이다
func (o jsonObject) get(key string) any {
	for _, m := range o {
		if strings.ToLower(m.key) == key {
			return m.value
		}
	}
	return nil
}

var errDuplicateKey = errors.New("duplicate key")

// loadJSON은 JSON 값 하나를 읽는다. 객체는 jsonObject, 배열은 []any, 수는 json.Number다.
// 어느 객체에서든 키가 겹치면(대소문자 구분 없이) errDuplicateKey
func loadJSON(body []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	value, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing data")
	}
	return value, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch tok {
	case json.Delim('{'):
		object := jsonObject{}
		seen := map[string]bool{}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key := keyTok.(string)
			if seen[strings.ToLower(key)] {
				return nil, errDuplicateKey
			}
			seen[strings.ToLower(key)] = true
			value, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			object = append(object, jsonMember{key, value})
		}
		_, err := dec.Token()
		return object, err
	case json.Delim('['):
		array := []any{}
		for dec.More() {
			value, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		_, err := dec.Token()
		return array, err
	}
	return tok, nil
}

func writeJSON(buf *bytes.Buffer, value any) {
	switch v := value.(type) {
	case jsonObject:
		buf.WriteByte('{')
		for i, m := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeJSON(buf, m.key)
			buf.WriteByte(':')
			writeJSON(buf, m.value)
		}
		buf.WriteByte('}')
	case []any:
		buf.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeJSON(buf, item)
		}
		buf.WriteByte(']')
	case json.Number:
		buf.WriteString(v.String())
	default:
		// string, bool, nil
		enc := json.NewEncoder(buf)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		buf.Truncate(buf.Len() - 1) // Encode가 붙인 줄바꿈
	}
}
