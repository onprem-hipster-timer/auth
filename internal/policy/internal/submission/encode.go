package submission

import (
	"bytes"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"reflect"
	"strings"
)

// encodeOptions는 제출 본문 타입 값을 JSON으로 쓰는 옵션이다. 받지 않은 필드(nil 포인터)만 빼고 빈 문자열은 쓴다.
// 객체 필드의 내용은 받은 표기(수, 문자열의 이스케이프)대로 쓴다.
var encodeOptions = json.JoinOptions(
	jsonv1.OmitEmptyWithLegacySemantics(true),
	jsontext.PreserveRawStrings(true),
	jsontext.AllowInvalidUTF8(true),
)

// Encode는 Kratos에 넘기는 본문이다. 받은 필드만 받은 값으로 담는다. JSON은 제출 본문 타입의 필드 순서로, 폼은 키를
// 정렬해 쓴다.
func (s *Submission) Encode() ([]byte, error) {
	if s.form {
		values := url.Values{}
		for key, value := range s.formFields {
			values.Set(key, value)
		}
		return []byte(values.Encode()), nil
	}
	return json.Marshal(s.value.Interface(), encodeOptions)
}

// DropTraitsEmail은 traits에서 키가 대소문자 구분 없이 email인 값을 뺀다. 나머지 traits는 받은 순서와 표기대로 둔다.
func (s *Submission) DropTraitsEmail() error {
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
