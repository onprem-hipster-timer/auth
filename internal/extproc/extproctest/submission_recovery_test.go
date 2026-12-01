package extproctest

import (
	"testing"
)

const recoveryPath = "/identity/self-service/recovery?flow=a"

// recoveryAddressFields는 복구 code 제출에서 받지 않는 필드다.
var recoveryAddressFields = []string{"recovery_address", "recovery_select_address", "recovery_confirm_address", "screen"}

func TestProcessRecoveryAddressFields(t *testing.T) {
	for _, field := range recoveryAddressFields {
		t.Run("복구 code JSON에 "+field+"가 있으면 400 undefined_field로 답한다", func(t *testing.T) {
			body := `{"method":"code","email":"a@example.com","` + field + `":"previous"}`
			assertResponse(t, submitBody(t, open(t, &fakeCourier{}), "POST", recoveryPath, jsonType, body), undefinedField(field))
		})
		t.Run("복구 code 폼에 "+field+"가 있으면 400 undefined_field로 답한다", func(t *testing.T) {
			body := "method=code&email=a%40example.com&" + field + "=previous"
			assertResponse(t, submitBody(t, open(t, &fakeCourier{}), "POST", recoveryPath, formType, body), undefinedField(field))
		})
	}
	for _, c := range []struct{ name, contentType, body, field string }{
		{"대소문자가 다른 키로 보낸 JSON", jsonType, `{"method":"code","Screen":"previous"}`, "Screen"},
		{"대소문자가 다른 키로 보낸 폼", formType, "method=code&RECOVERY_ADDRESS=a%40example.com", "RECOVERY_ADDRESS"},
		{"값이 문자열이 아닌 JSON", jsonType, `{"method":"code","recovery_confirm_address":1}`, "recovery_confirm_address"},
		{"code와 함께 보낸 JSON", jsonType, `{"method":"code","code":"123456","screen":"previous"}`, "screen"},
	} {
		t.Run("복구 code 제출의 주소 선택 필드를 "+c.name+"도 400 undefined_field로 답한다", func(t *testing.T) {
			assertResponse(t, submitBody(t, open(t, &fakeCourier{}), "POST", recoveryPath, c.contentType, c.body), undefinedField(c.field))
		})
	}
	for name, body := range map[string]string{
		"email만 보낸 복구 code JSON": `{"method":"code","email":"a@example.com"}`,
		"code만 보낸 복구 code JSON":  `{"method":"code","code":"123456"}`,
	} {
		t.Run(name+"은 넘긴다", func(t *testing.T) {
			assertForwarded(t, submitBody(t, open(t, &fakeCourier{}), "POST", recoveryPath, jsonType, body))
		})
	}
}
