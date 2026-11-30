package policy

import (
	"testing"
)

func TestResponseIdentityID(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"로그인 응답은 session.identity.id다", `{"session_token":"t","session":{"identity":{"id":"identity-1"}}}`, "identity-1"},
		{"session과 identity가 다르면 session.identity.id다", `{"identity":{"id":"b"},"session":{"identity":{"id":"a"}}}`, "a"},
		{"session이 없으면 identity.id다", `{"identity":{"id":"identity-3"}}`, "identity-3"},
		{"session.identity.id가 비면 identity.id다", `{"session":{"identity":{"id":""}},"identity":{"id":"c"}}`, "c"},
		{"identity에 id가 없으면 빈 값이다", `{"session":{"identity":{}}}`, ""},
		{"id가 문자열이 아니면 빈 값이다", `{"identity":{"id":1}}`, ""},
		{"JSON 배열이면 빈 값이다", `["not","an","object"]`, ""},
		{"JSON이 아니면 빈 값이다", `not json`, ""},
		{"본문이 비면 빈 값이다", ``, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := responseIdentityID([]byte(c.body)); got != c.want {
				t.Fatalf("responseIdentityID = %q", got)
			}
		})
	}
}
