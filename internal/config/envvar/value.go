package envvar

import (
	"errors"
	"strconv"
)

// Bool은 환경 변수를 strconv.ParseBool로 읽는다. 없거나 비었으면 Default를 읽는다.
func (v Var) Bool() (bool, error) {
	return strconv.ParseBool(v.Value())
}

// PositiveInt는 환경 변수를 10진 정수로 읽는다. 없거나 비었으면 Default를 읽는다. 1보다 작으면 오류를 반환한다.
func (v Var) PositiveInt() (int, error) {
	value := v.Value()
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}
	if n < 1 {
		return 0, errors.New("1보다 작은 값: " + value)
	}
	return n, nil
}
