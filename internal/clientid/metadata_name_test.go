package clientid_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

var (
	acceptedNames = []struct{ name, value, want string }{
		{"한 글자", "a", "a"},
		{"100자", strings.Repeat("a", 100), strings.Repeat("a", 100)},
		{"한글 100자", strings.Repeat("앱", 100), strings.Repeat("앱", 100)},
		{"앞뒤 공백을 빼면 100자", "  " + strings.Repeat("a", 100) + " ", strings.Repeat("a", 100)},
		{"가운데 공백이 있는 이름", " 내 앱 ", "내 앱"},
		{"전각 공백으로 둘러싼 이름", "\u3000내 앱\u3000", "내 앱"},
		{"결합 문자가 있는 이름", "e\u0301", "e\u0301"},
	}
	// refusedNames의 이름은 받지 않는 까닭이다.
	refusedNames = []struct{ name, value string }{
		{"빈 문자열", ""},
		{"공백만", "   "},
		{"101자", strings.Repeat("a", 101)},
		{"한글 101자", strings.Repeat("앱", 101)},
		{"앞의 탭", "\t내 앱"},
		{"가운데 줄바꿈", "내\n앱"},
		{"끝의 캐리지 리턴", "내 앱\r"},
		{"NUL", "내\x00앱"},
		{"DEL", "내\x7f앱"},
		{"C1 제어 문자 NEL", "내\u0085앱"},
		{"C1 제어 문자 CSI", "내\u009b앱"},
		{"오른쪽에서 왼쪽 덮어쓰기", "내\u202e앱"},
		{"왼쪽에서 오른쪽 격리", "\u2066내 앱\u2069"},
		{"오른쪽에서 왼쪽 표시", "내\u200f앱"},
		{"폭 없는 공백", "내\u200b앱"},
		{"폭 없는 이음자", "내\u200d앱"},
		{"BOM", "\ufeff내 앱"},
		{"소프트 하이픈", "내\u00ad앱"},
		{"줄 구분자", "내\u2028앱"},
		{"문단 구분자", "내\u2029앱"},
	}
)

func TestParseName(t *testing.T) {
	t.Run("client_name이 없으면 이름은 빈 문자열이다", func(t *testing.T) {
		assert.Empty(t, parsed(t, "client_name", nil).Name)
	})
	for _, a := range acceptedNames {
		t.Run("client_name이 "+a.name+"이면 앞뒤 공백을 뺀 이름이다", func(t *testing.T) {
			assert.Equal(t, a.want, parsed(t, "client_name", a.value).Name)
		})
	}
	for _, r := range refusedNames {
		t.Run("client_name에 "+r.name+"이 있는 문서는 받지 않는다", func(t *testing.T) {
			_, err := parse(t, map[string]any{"client_name": r.value})
			requireFailure(t, err, clientid.ReasonInvalidDocument, false)
		})
	}
}
