package submission

import (
	"net/url"
	"strings"
)

func readForm(submitPath string, body []byte) (*Submission, error) {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, ErrUnreadable
	}
	seen := map[string]bool{}
	method, hasMethod := "", false
	for key, list := range values {
		lower := strings.ToLower(key)
		if len(list) > 1 || seen[lower] || lower == traitsField {
			return nil, ErrUnreadable
		}
		seen[lower] = true
		if strings.EqualFold(key, methodField) {
			method, hasMethod = list[0], true
		}
	}
	kind, err := pickBody(submitPath, method, hasMethod)
	if kind == nil {
		return &Submission{form: true}, err
	}
	sub := &Submission{form: true, method: method, body: kind, formFields: map[string]string{}}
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
		return "", &UnknownFieldError{Method: method, Name: key}
	case !nested && b.objects[name]:
		return "", &WrongTypeError{Method: method, Name: name, Want: b.want(name)}
	case nested:
		return name + "." + rest, nil
	}
	return name, nil
}
