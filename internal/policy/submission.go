package policy

import (
	"bytes"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"mime"
	"net/url"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const (
	jsonMediaType = "application/json"
	formMediaType = "application/x-www-form-urlencoded"
)

// 본문에서 읽는 필드 이름.
const (
	methodField = "method"
	traitsField = "traits"
	emailField  = "email"
	handleField = "handle"
)

// submission은 셀프서비스 제출 본문을 한 번 읽은 값이다. 검사 단계는 이 값만 읽고, Kratos에 넘기는 본문은 이 값으로 다시
// 만든다(encode). 필드는 method의 제출 본문 타입(submitBodies, internal/ory/kratosapi)이 정의한 것이다.
type submission struct {
	form bool
	// method는 제출 본문 타입을 고른 method다. 설정 제출에서 method가 없거나 문자열이 아니거나 명세에 없는 값이면 빈 값이고,
	// 이때 body는 nil이다(설정 변경 세션 단계가 거절한다)
	method string
	body   *submitBody
	// value는 JSON 본문을 읽은 제출 본문 타입 값(포인터)이다
	value reflect.Value
	// formFields는 폼 본문의 키 → 값이다. 키는 필드 이름이고, 객체 필드의 하위 값은 점으로 이은 키(traits.email)다
	formFields map[string]string
}

// 본문을 읽지 못한 까닭. errUnreadable은 표현 규칙(readSubmission)을 어긴 본문이다.
var (
	errUnreadable = errors.New("본문을 읽을 수 없음")
	errNoMethod   = errors.New("제출 본문 타입을 고를 method가 없음")
)

// unknownFieldError는 method의 제출 본문 타입이 정의하지 않은 필드다. name은 받은 키 그대로다.
type unknownFieldError struct {
	method, name string
}

func (e *unknownFieldError) Error() string { return "정의되지 않은 필드 " + e.name }

// wrongTypeError는 값의 JSON 형식이 제출 본문 타입과 다른 필드다. want는 받는 형식(문자열, 불리언, 객체)이다.
type wrongTypeError struct {
	method, name, want string
}

func (e *wrongTypeError) Error() string { return "형식이 다른 필드 " + e.name }

// mediaType은 Content-Type의 미디어 타입(소문자, 앞뒤 공백 없이)이다. 매개변수는 읽을 수 없어도 보지 않는다.
func mediaType(contentType string) string {
	media, _, _ := mime.ParseMediaType(contentType)
	return media
}

// readSubmission은 제출 경로 submitPath의 본문을 읽는다.
//
//   - 미디어 타입은 application/json이나 application/x-www-form-urlencoded. 그 밖은 errUnreadable
//   - JSON: UTF-8이고 JSON 객체 하나이며, 어느 객체에서든 키가 겹치지 않고(대소문자 구분 없이), 최상위 키에 점이 없고,
//     traits(키는 대소문자 구분 없이)가 있으면 객체다. 수가 float64 범위를 넘으면 읽을 수 없다. 짝 없는 서로게이트
//     이스케이프(\ud800 등)는 U+FFFD로 읽는다. 어기면 errUnreadable
//   - 폼: UTF-8이고 url.ParseQuery로 읽히며, 키가 겹치지 않고(대소문자 구분 없이), traits 필드(대소문자 구분 없이)가
//     없다. 어기면 errUnreadable
//   - method(키는 대소문자 구분 없이)가 그 경로의 제출 본문 타입(submitBodies)을 고르는 문자열이어야 한다. 아니면
//     errNoMethod이다. 설정 제출은 오류 없이 method가 빈 submission이다
//   - 최상위 필드는 그 타입이 정의한 이름이어야 한다. 이름은 대소문자 구분 없이(strings.EqualFold) 맞추고 정의한 이름으로
//     바꾼다. 폼의 점으로 이은 키는 객체 필드의 하위 값이다. 아니면 unknownFieldError
//   - JSON 값의 형식은 그 타입의 필드와 같아야 한다(문자열 필드는 문자열, 불리언 필드는 불리언, 객체 필드는 객체이고 null은
//     받지 않는다). 폼은 객체 필드를 점으로 이은 키로만 받는다. 아니면 wrongTypeError
func readSubmission(submitPath, contentType string, body []byte) (*submission, error) {
	if !utf8.Valid(body) {
		return nil, errUnreadable
	}
	switch mediaType(contentType) {
	case formMediaType:
		return readForm(submitPath, body)
	case jsonMediaType:
		return readJSON(submitPath, body)
	}
	return nil, errUnreadable
}

// pickBody는 submitPath에서 method가 고르는 제출 본문 타입이다. 설정 제출이 고르지 못하면 body가 nil이고 err가 nil이다.
func pickBody(submitPath string, method string, isString bool) (*submitBody, error) {
	body := submitBodies[submitPath][method]
	switch {
	case isString && body != nil:
		return body, nil
	case submitPath == layout.SettingsSubmitPath:
		return nil, nil
	}
	return nil, errNoMethod
}

// jsonOptions는 JSON 본문을 제출 본문 타입으로 읽는 옵션이다. 정의하지 않은 이름과 겹치는 이름(strings.EqualFold로
// 같은 이름)을 받지 않는다.
var jsonOptions = json.JoinOptions(
	json.RejectUnknownMembers(true),
	json.MatchCaseInsensitiveNames(true),
	jsonv1.MatchCaseSensitiveDelimiter(true),
	jsontext.AllowInvalidUTF8(true),
)

func readJSON(submitPath string, body []byte) (*submission, error) {
	data, ok := decodeJSON(body)
	top, isObject := data.(map[string]any)
	if !ok || !isObject || hasCaseInsensitiveDuplicate(data) {
		return nil, errUnreadable
	}
	var method any
	for key, value := range top {
		_, traitsObject := value.(map[string]any)
		if strings.Contains(key, ".") || strings.EqualFold(key, traitsField) && !traitsObject {
			return nil, errUnreadable
		}
		if strings.EqualFold(key, methodField) {
			method = value
		}
	}
	name, isString := method.(string)
	kind, err := pickBody(submitPath, name, isString)
	if kind == nil {
		return &submission{}, err
	}
	value := reflect.New(kind.typ)
	if err := json.Unmarshal(body, value.Interface(), jsonOptions); err != nil {
		return nil, decodeError(kind, name, err)
	}
	for key, item := range top {
		field, _ := kind.field(key)
		_, isObject := item.(map[string]any)
		if item == nil || kind.objects[field] && !isObject {
			return nil, &wrongTypeError{method: name, name: field, want: kind.want(field)}
		}
	}
	return &submission{method: name, body: kind, value: value}, nil
}

// decodeError는 제출 본문 타입으로 읽지 못한 오류 err를 unknownFieldError, wrongTypeError, errUnreadable로 나눈다.
func decodeError(kind *submitBody, method string, err error) error {
	var semantic *json.SemanticError
	if !errors.As(err, &semantic) {
		return errUnreadable
	}
	var first string
	for token := range semantic.JSONPointer.Tokens() {
		first = token
		break
	}
	if errors.Is(err, json.ErrUnknownName) {
		return &unknownFieldError{method: method, name: first}
	}
	field, ok := kind.field(first)
	if !ok {
		return errUnreadable
	}
	return &wrongTypeError{method: method, name: field, want: kind.want(field)}
}

// want는 필드 name이 받는 JSON 형식이다.
func (b *submitBody) want(name string) string {
	if b.objects[name] {
		return "객체"
	}
	if b.typ.Field(b.fields[name]).Type.Elem().Kind() == reflect.Bool {
		return "불리언"
	}
	return "문자열"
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

func readForm(submitPath string, body []byte) (*submission, error) {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, errUnreadable
	}
	seen := map[string]bool{}
	method, hasMethod := "", false
	for key, list := range values {
		lower := strings.ToLower(key)
		if len(list) > 1 || seen[lower] || lower == traitsField {
			return nil, errUnreadable
		}
		seen[lower] = true
		if strings.EqualFold(key, methodField) {
			method, hasMethod = list[0], true
		}
	}
	kind, err := pickBody(submitPath, method, hasMethod)
	if kind == nil {
		return &submission{form: true}, err
	}
	sub := &submission{form: true, method: method, body: kind, formFields: map[string]string{}}
	for key, list := range values {
		canonical, err := kind.formKey(method, key)
		if err != nil {
			return nil, err
		}
		sub.formFields[canonical] = list[0]
	}
	return sub, nil
}

// formKey는 폼 키 key의 앞 조각(점 앞)을 필드 이름으로 맞춘 키다. 점으로 이은 키는 앞 조각이 객체 필드여야 하고, 객체
// 필드는 점으로 이은 키로만 받는다.
func (b *submitBody) formKey(method, key string) (string, error) {
	head, rest, nested := strings.Cut(key, ".")
	name, ok := b.field(head)
	switch {
	case !ok || nested && !b.objects[name]:
		return "", &unknownFieldError{method: method, name: key}
	case !nested && b.objects[name]:
		return "", &wrongTypeError{method: method, name: name, want: b.want(name)}
	case nested:
		return name + "." + rest, nil
	}
	return name, nil
}

// encodeOptions는 제출 본문 타입 값을 JSON으로 쓰는 옵션이다. 받지 않은 필드(nil 포인터)만 빼고 빈 문자열은 쓴다.
// 객체 필드의 내용은 받은 표기(수, 문자열의 이스케이프)대로 쓴다.
var encodeOptions = json.JoinOptions(
	jsonv1.OmitEmptyWithLegacySemantics(true),
	jsontext.PreserveRawStrings(true),
	jsontext.AllowInvalidUTF8(true),
)

// encode는 Kratos에 넘기는 본문이다. 받은 필드만 받은 값으로 담는다. JSON은 제출 본문 타입의 필드 순서로, 폼은 키를
// 정렬해 쓴다.
func (s *submission) encode() ([]byte, error) {
	if s.form {
		values := url.Values{}
		for key, value := range s.formFields {
			values.Set(key, value)
		}
		return []byte(values.Encode()), nil
	}
	return json.Marshal(s.value.Interface(), encodeOptions)
}

// field는 JSON 제출의 필드 name 값(포인터가 가리키는 값)이다. 받지 않은 필드면 ok가 false다.
func (s *submission) field(name string) (reflect.Value, bool) {
	i, ok := s.body.fields[name]
	if !ok {
		return reflect.Value{}, false
	}
	f := s.value.Elem().Field(i)
	if f.IsNil() {
		return reflect.Value{}, false
	}
	return f.Elem(), true
}

// values는 path(최상위 필드 이름, 그 아래 traits 안의 키) 자리의 값이다. traits 안의 키는 대소문자 구분 없이 찾는다.
// 문자열 필드는 string이고, 객체 필드 안의 값은 decodeJSON으로 읽은 값이다. 값이 없으면 빈 목록이다.
func (s *submission) values(path ...string) []any {
	if s.body == nil {
		return nil
	}
	if s.form {
		want := strings.Join(path, ".")
		for key, value := range s.formFields {
			if strings.EqualFold(key, want) {
				return []any{value}
			}
		}
		return nil
	}
	f, ok := s.field(path[0])
	if !ok {
		return nil
	}
	if len(path) == 1 {
		return []any{f.Interface()}
	}
	value, _ := decodeJSON(f.Interface().(jsontext.Value))
	for _, key := range path[1:] {
		object, _ := value.(map[string]any)
		value, ok = nil, false
		for name, item := range object {
			if strings.EqualFold(name, key) {
				value, ok = item, true
			}
		}
		if !ok {
			return nil
		}
	}
	return []any{value}
}

// dropTraitsEmail은 traits에서 키가 대소문자 구분 없이 email인 값을 뺀다. 나머지 traits는 받은 순서와 표기대로 둔다.
func (s *submission) dropTraitsEmail() error {
	if s.form {
		for key := range s.formFields {
			if strings.EqualFold(key, traitsField+"."+emailField) {
				delete(s.formFields, key)
			}
		}
		return nil
	}
	f, ok := s.field(traitsField)
	if !ok {
		return nil
	}
	traits, err := withoutMember(f.Interface().(jsontext.Value), emailField)
	if err != nil {
		return err
	}
	f.Set(reflect.ValueOf(traits))
	return nil
}

// withoutMember는 JSON 객체 object에서 이름이 대소문자 구분 없이 name인 멤버를 뺀 객체다. 나머지 멤버는 받은 순서와
// 표기대로 둔다.
func withoutMember(object jsontext.Value, name string) (jsontext.Value, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(object), jsontext.AllowInvalidUTF8(true))
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out, jsontext.AllowInvalidUTF8(true), jsontext.PreserveRawStrings(true))
	if _, err := dec.ReadToken(); err != nil {
		return nil, err
	}
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return nil, err
	}
	for dec.PeekKind() == '"' {
		key, err := dec.ReadValue()
		if err != nil {
			return nil, err
		}
		key = key.Clone()
		value, err := dec.ReadValue()
		if err != nil {
			return nil, err
		}
		var keyName string
		if err := json.Unmarshal(key, &keyName, jsontext.AllowInvalidUTF8(true)); err != nil {
			return nil, err
		}
		if strings.EqualFold(keyName, name) {
			continue
		}
		if err := enc.WriteValue(key); err != nil {
			return nil, err
		}
		if err := enc.WriteValue(value); err != nil {
			return nil, err
		}
	}
	if err := enc.WriteToken(jsontext.EndObject); err != nil {
		return nil, err
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}
