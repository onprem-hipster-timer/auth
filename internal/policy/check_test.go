package policy

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// captureLog는 f가 남긴 로그(날짜 없이)다.
func captureLog(t *testing.T, f func()) string {
	t.Helper()
	var buf bytes.Buffer
	flags, out := log.Flags(), log.Writer()
	log.SetFlags(0)
	log.SetOutput(&buf)
	t.Cleanup(func() {
		log.SetFlags(flags)
		log.SetOutput(out)
	})
	f()
	return buf.String()
}

func TestLogSubmissionRefusal(t *testing.T) {
	refuse := func(body string) string {
		return captureLog(t, func() {
			r := newRequest(&Request{Method: "POST", Path: "/self-service/login?flow=a", ContentType: jsonType}, []byte(body))
			for _, step := range CheckSteps {
				if step.refuse(&Rules{}, t.Context(), r) != nil {
					return
				}
			}
		})
	}
	t.Run("정의되지 않은 필드는 경로, method, 필드 이름을 남기고 값은 남기지 않는다", func(t *testing.T) {
		got := refuse(`{"method":"password","x\n1":"secret-value"}`)
		require.Equal(t, `POST `+layout.LoginSubmitPath+` 제출의 method "password"가 정의하지 않은 필드 "x\n1"가 있어 거절함`+"\n", got)
	})
	t.Run("필드 이름은 64바이트까지만 남긴다", func(t *testing.T) {
		got := refuse(`{"method":"password","` + strings.Repeat("a", 100) + `":"v"}`)
		require.Contains(t, got, `"`+strings.Repeat("a", 64)+`"`)
		require.NotContains(t, got, strings.Repeat("a", 65))
	})
	t.Run("형식이 다른 필드는 필드 이름과 받는 형식을 남기고 값은 남기지 않는다", func(t *testing.T) {
		got := refuse(`{"method":"password","Password":12345}`)
		require.Equal(t, `POST `+layout.LoginSubmitPath+` 제출의 method "password"에서 필드 "password"의 형식이 달라 거절함(받는 형식: 문자열)`+"\n", got)
	})
	t.Run("method가 없으면 경로만 남긴다", func(t *testing.T) {
		got := refuse(`{"identifier":"a@example.com"}`)
		require.Equal(t, `POST `+layout.LoginSubmitPath+` 제출의 method가 그 경로에 정의된 값이 아니어서 거절함`+"\n", got)
	})
	t.Run("본문의 표현으로 거절한 제출은 로그를 남기지 않는다", func(t *testing.T) {
		require.Empty(t, refuse(`{"method":"password","method":"x"}`))
	})
}
