package submission

import (
	"encoding/json/jsontext"
	"reflect"
	"strings"
)

// 본문에서 읽는 필드 이름.
const (
	methodField = "method"
	traitsField = "traits"
	emailField  = "email"
	handleField = "handle"
)

// 로그인 식별자의 필드 (password_identifier는 이전 이름).
var loginIdentifierFields = []string{"identifier", "password_identifier"}

// Submission은 셀프서비스 제출 본문을 한 번 읽은 값이다. 검사 단계는 이 값만 읽고, Kratos에 넘기는 본문은 이 값으로 다시
// 만든다(Encode). 필드는 method의 제출 본문 타입(submitBodies, internal/ory/kratosapi)이 정의한 것이다.
type Submission struct {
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

// Method는 제출 본문 타입을 고른 method다. 설정 제출에서 고르지 못했으면 빈 값이다.
func (s *Submission) Method() string { return s.method }

// LoginIdentifiers는 로그인 식별자 자리(identifier, password_identifier)의 값들이다.
func (s *Submission) LoginIdentifiers() []any {
	var found []any
	for _, field := range loginIdentifierFields {
		found = append(found, s.values(field)...)
	}
	return found
}

// Email은 email 필드의 값이다(인증·복구의 식별자).
func (s *Submission) Email() []any { return s.values(emailField) }

// TraitsEmail은 traits 안 email의 값이다(가입의 식별자).
func (s *Submission) TraitsEmail() []any { return s.values(traitsField, emailField) }

// TraitsHandle은 traits 안 handle의 값이다.
func (s *Submission) TraitsHandle() []any { return s.values(traitsField, handleField) }

// field는 JSON 제출의 필드 name 값(포인터가 가리키는 값)이다. 받지 않은 필드면 ok가 false다.
func (s *Submission) field(name string) (reflect.Value, bool) {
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
func (s *Submission) values(path ...string) []any {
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

// Method는 제출 경로가 받는 method 하나와 그 method가 정의한 최상위 필드다.
type Method struct {
	Method string
	Fields []Field
}

// Field는 최상위 필드 하나다. Kind는 JSON 값의 형식(문자열, 불리언, 객체)이다.
type Field struct {
	Name, Kind string
}
