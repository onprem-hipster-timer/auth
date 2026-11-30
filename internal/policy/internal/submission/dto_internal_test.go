package submission

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestSubmissionValues(t *testing.T) {
	t.Run("JSON 문자열 필드는 문자열로, traits 안의 값은 읽은 JSON 값으로 돌려준다", func(t *testing.T) {
		sub := read(t, layout.RegistrationSubmitPath, jsonType, `{"method":"password","password":"p","traits":{"Email":1}}`)
		require.Equal(t, []any{"p"}, sub.values("password"))
		require.Equal(t, []any{float64(1)}, sub.values(traitsField, emailField))
		require.Empty(t, sub.values("csrf_token"))
		require.Empty(t, sub.values(traitsField, handleField))
	})
	t.Run("폼 traits 하위 키는 대소문자 구분 없이 찾는다", func(t *testing.T) {
		sub := read(t, layout.RegistrationSubmitPath, formType, "method=password&traits.EMAIL=a")
		require.Equal(t, []any{"a"}, sub.values(traitsField, emailField))
	})
	t.Run("JSON 필드 값의 구조체 타입은 제출 본문 타입이다", func(t *testing.T) {
		sub := read(t, layout.LoginSubmitPath, jsonType, `{"method":"password"}`)
		require.Equal(t, submitBodyTypes[layout.LoginSubmitPath]["password"], reflect.TypeOf(sub.value.Elem().Interface()))
	})
}
