// Package submission은 Kratos 셀프서비스 제출 본문을 읽고 다시 만든다. 본문은 제출 경로와 method가 고르는 제출 본문
// 타입(internal/ory/kratosapi)으로 한 번 읽고(Read), 검사는 읽은 값(Submission)만 보며, Kratos에 넘기는 본문은 읽은 값으로
// 다시 만든다(Submission.Encode). 읽지 못한 까닭은 ErrUnreadable, ErrNoMethod, UnknownFieldError, WrongTypeError로 나눈다.
package submission

import (
	"errors"
	"mime"
	"unicode/utf8"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const (
	jsonMediaType = "application/json"
	formMediaType = "application/x-www-form-urlencoded"
)

// 본문을 읽지 못한 까닭. ErrUnreadable은 표현 규칙(Read)을 어긴 본문이다.
var (
	ErrUnreadable = errors.New("본문을 읽을 수 없음")
	ErrNoMethod   = errors.New("제출 본문 타입을 고를 method가 없음")
)

// UnknownFieldError는 method의 제출 본문 타입이 정의하지 않은 필드다. Name은 받은 키 그대로다.
type UnknownFieldError struct {
	Method, Name string
}

func (e *UnknownFieldError) Error() string { return "정의되지 않은 필드 " + e.Name }

// WrongTypeError는 값의 JSON 형식이 제출 본문 타입과 다른 필드다. Want는 받는 형식(문자열, 불리언, 객체)이다.
type WrongTypeError struct {
	Method, Name, Want string
}

func (e *WrongTypeError) Error() string { return "형식이 다른 필드 " + e.Name }

// mediaType은 Content-Type의 미디어 타입(소문자, 앞뒤 공백 없이)이다. 매개변수는 읽을 수 없어도 보지 않는다.
func mediaType(contentType string) string {
	media, _, _ := mime.ParseMediaType(contentType)
	return media
}

// Read는 제출 경로 submitPath의 본문을 읽는다.
//
//   - 미디어 타입은 application/json이나 application/x-www-form-urlencoded. 그 밖은 ErrUnreadable
//   - JSON: UTF-8이고 JSON 객체 하나이며, 어느 객체에서든 키가 겹치지 않고(대소문자 구분 없이), 최상위 키에 점이 없고,
//     traits(키는 대소문자 구분 없이)가 있으면 객체다. 수가 float64 범위를 넘으면 읽을 수 없다. 짝 없는 서로게이트
//     이스케이프(\ud800 등)는 U+FFFD로 읽는다. 어기면 ErrUnreadable
//   - 폼: UTF-8이고 url.ParseQuery로 읽히며, 키가 겹치지 않고(대소문자 구분 없이), traits 필드(대소문자 구분 없이)가
//     없다. 어기면 ErrUnreadable
//   - method(키는 대소문자 구분 없이)가 그 경로의 제출 본문 타입(submitBodies)을 고르는 문자열이어야 한다. 아니면
//     ErrNoMethod이다. 설정 제출은 오류 없이 method가 빈 Submission이다
//   - 최상위 필드는 그 타입이 정의한 이름이어야 한다. 이름은 대소문자 구분 없이(strings.EqualFold) 맞추고 정의한 이름으로
//     바꾼다. 폼의 점으로 이은 키는 객체 필드의 하위 값이다. 아니면 UnknownFieldError
//   - JSON 값의 형식은 그 타입의 필드와 같아야 한다(문자열 필드는 문자열, 불리언 필드는 불리언, 객체 필드는 객체이고 null은
//     받지 않는다). 폼은 객체 필드를 점으로 이은 키로만 받는다. 아니면 WrongTypeError
func Read(submitPath, contentType string, body []byte) (*Submission, error) {
	if !utf8.Valid(body) {
		return nil, ErrUnreadable
	}
	switch mediaType(contentType) {
	case formMediaType:
		return readForm(submitPath, body)
	case jsonMediaType:
		return readJSON(submitPath, body)
	}
	return nil, ErrUnreadable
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
	return nil, ErrNoMethod
}
