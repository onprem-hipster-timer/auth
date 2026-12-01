package submission

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// jsonOptions는 JSON 본문을 제출 본문 타입으로 읽는 옵션이다. 정의하지 않은 이름과 겹치는 이름(strings.EqualFold로
// 같은 이름)을 받지 않는다.
var jsonOptions = json.JoinOptions(
	json.RejectUnknownMembers(true),
	json.MatchCaseInsensitiveNames(true),
	jsonv1.MatchCaseSensitiveDelimiter(true),
	jsontext.AllowInvalidUTF8(true),
)

func readJSON(submitPath string, body []byte) (*Submission, error) {
	data, ok := decodeJSON(body)
	top, isObject := data.(map[string]any)
	if !ok || !isObject || hasCaseInsensitiveDuplicate(data) {
		return nil, ErrUnreadable
	}
	var method any
	for key, value := range top {
		_, traitsObject := value.(map[string]any)
		if strings.Contains(key, ".") || strings.EqualFold(key, traitsField) && !traitsObject {
			return nil, ErrUnreadable
		}
		if strings.EqualFold(key, methodField) {
			method = value
		}
	}
	name, isString := method.(string)
	kind, err := pickBody(submitPath, name, isString)
	if kind == nil {
		return &Submission{}, err
	}
	for _, key := range slices.Sorted(maps.Keys(top)) {
		if kind.refuses(key) {
			return nil, &UnknownFieldError{Method: name, Name: key}
		}
	}
	value := reflect.New(kind.typ)
	if err := json.Unmarshal(body, value.Interface(), jsonOptions); err != nil {
		return nil, decodeError(kind, name, err)
	}
	for key, item := range top {
		field, _ := kind.field(key)
		_, isObject := item.(map[string]any)
		if item == nil || kind.objects[field] && !isObject {
			return nil, &WrongTypeError{Method: name, Name: field, Want: kind.want(field)}
		}
	}
	return &Submission{method: name, body: kind, value: value}, nil
}

// decodeError는 제출 본문 타입으로 읽지 못한 오류 err를 UnknownFieldError, WrongTypeError, ErrUnreadable로 나눈다.
func decodeError(kind *submitBody, method string, err error) error {
	var semantic *json.SemanticError
	if !errors.As(err, &semantic) {
		return ErrUnreadable
	}
	var first string
	for token := range semantic.JSONPointer.Tokens() {
		first = token
		break
	}
	if errors.Is(err, json.ErrUnknownName) {
		return &UnknownFieldError{Method: method, Name: first}
	}
	field, ok := kind.field(first)
	if !ok {
		return ErrUnreadable
	}
	return &WrongTypeError{Method: method, Name: field, Want: kind.want(field)}
}

// decodeJSON은 UTF-8 본문을 JSON 값 하나로 읽는다. 짝 없는 서로게이트 이스케이프(\ud800 등)는 U+FFFD로 읽는다.
func decodeJSON(body []byte) (any, bool) {
	var data any
	if json.Unmarshal(body, &data, jsontext.AllowInvalidUTF8(true)) != nil {
		return nil, false
	}
	return data, true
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
