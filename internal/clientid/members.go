package clientid

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

// members는 문서의 멤버다.
type members map[string]jsontext.Value

// value는 name 멤버를 out으로 읽고 멤버가 있는지 돌려준다. 값이 null이거나 out의 타입으로 읽을 수 없으면 오류다.
func (m members) value(name string, out any) (bool, error) {
	v, ok := m[name]
	if !ok {
		return false, nil
	}
	if v.Kind() == 'n' || json.Unmarshal(v, out) != nil {
		return true, fmt.Errorf("%s의 JSON 타입이 맞지 않음", name)
	}
	return true, nil
}

// text는 문자열 멤버 name이다. 멤버가 없으면 오류다.
func (m members) text(name string) (string, error) {
	var s string
	ok, err := m.value(name, &s)
	if err == nil && !ok {
		err = fmt.Errorf("%s가 없음", name)
	}
	return s, err
}

// list는 문자열 배열 멤버 name이다. 항목이 null이면 오류다.
func (m members) list(name string) ([]string, bool, error) {
	var items []*string
	ok, err := m.value(name, &items)
	if err != nil || !ok {
		return nil, ok, err
	}
	out := make([]string, len(items))
	for i, item := range items {
		if item == nil {
			return nil, true, fmt.Errorf("%s에 null 항목이 있음", name)
		}
		out[i] = *item
	}
	return out, true, nil
}
