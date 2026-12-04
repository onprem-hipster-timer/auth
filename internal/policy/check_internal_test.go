package policy

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const (
	formType = "application/x-www-form-urlencoded"
	jsonType = "application/json"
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
	t.Run("64바이트 경계에 걸친 문자는 남기지 않고 그 앞까지 남긴다", func(t *testing.T) {
		got := refuse(`{"method":"password","` + strings.Repeat("a", 62) + `가":"v"}`)
		require.Contains(t, got, `"`+strings.Repeat("a", 62)+`"`)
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

// bodyStep은 "본문 형식" 단계다.
func bodyStep(t *testing.T) CheckStep {
	t.Helper()
	for _, step := range CheckSteps {
		if step.Name == "본문 형식" {
			return step
		}
	}
	t.Fatal("본문 형식 단계가 없음")
	return CheckStep{}
}

func TestSubmissionRefusal(t *testing.T) {
	refuse := func(path, contentType, body string) *Refusal {
		r := newRequest(&Request{Method: "POST", Path: path + "?flow=a", ContentType: contentType}, []byte(body))
		return bodyStep(t).refuse(&Rules{}, t.Context(), r)
	}
	assertRefusal := func(t *testing.T, got *Refusal, body string) {
		t.Helper()
		require.Equal(t, &Refusal{Response: Response{Status: 400, Body: body}, Headers: []Header{{"content-type", jsonType}}}, got)
	}
	t.Run("읽을 수 없는 본문은 400 invalid_request_body로 답한다", func(t *testing.T) {
		assertRefusal(t, refuse(layout.LoginSubmitPath, jsonType, `{"method":"password","method":"password"}`),
			`{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`)
	})
	t.Run("method가 없는 본문은 400 invalid_method로 답한다", func(t *testing.T) {
		assertRefusal(t, refuse(layout.LoginSubmitPath, jsonType, `{"identifier":"a@example.com"}`),
			`{"error":{"id":"invalid_method","code":400,"status":"Bad Request","reason":"method가 없거나 이 요청에 쓸 수 없는 값입니다."}}`)
	})
	t.Run("method가 정의하지 않은 필드가 있는 본문은 400 undefined_field로 받은 이름을 답한다", func(t *testing.T) {
		assertRefusal(t, refuse(layout.RegistrationSubmitPath, formType, "method=password&X%22y=1"),
			`{"error":{"id":"undefined_field","code":400,"status":"Bad Request","reason":"method가 받지 않는 필드입니다: X\"y"}}`)
	})
	t.Run("폼 키를 풀어 UTF-8이 아닌 바이트가 나오면 U+FFFD로 바꿔 답한다", func(t *testing.T) {
		assertRefusal(t, refuse(layout.RegistrationSubmitPath, formType, "method=password&a%FFb=1"),
			`{"error":{"id":"undefined_field","code":400,"status":"Bad Request","reason":"method가 받지 않는 필드입니다: a`+"�"+`b"}}`)
	})
	t.Run("값의 형식이 다른 필드가 있는 본문은 400 invalid_field_type으로 정의된 이름과 받는 형식을 답한다", func(t *testing.T) {
		assertRefusal(t, refuse(layout.LoginSubmitPath, jsonType, `{"method":"password","Password":12345}`),
			`{"error":{"id":"invalid_field_type","code":400,"status":"Bad Request","reason":"필드의 값 형식이 맞지 않습니다: password(문자열)"}}`)
	})
	for _, c := range []struct{ name, contentType, body string }{
		{"method가 없는 JSON", jsonType, `{"password":"p"}`},
		{"method가 정의되지 않은 값인 폼", formType, "method=unknown"},
	} {
		t.Run("설정 변경의 "+c.name+"은 이 단계에서 거절하지 않는다", func(t *testing.T) {
			require.Nil(t, refuse(layout.SettingsSubmitPath, c.contentType, c.body))
		})
	}
}
