package envvar

import (
	"iter"
	"strings"
)

// Items는 환경 변수의 값을 쉼표로 나누고 앞뒤 공백을 뺀 항목이다. 값이 없으면 항목이 없고, 빈 항목은 빈 문자열로 준다.
func (v Var) Items() iter.Seq[string] {
	return func(yield func(string) bool) {
		raw := v.Value()
		if raw == "" {
			return
		}
		for item := range strings.SplitSeq(raw, ",") {
			if !yield(strings.TrimSpace(item)) {
				return
			}
		}
	}
}
