package policy

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestIdentifierKey(t *testing.T) {
	key := func(method, path, ip, contentType, body string) (string, bool) {
		sub := read(t, path, contentType, body)
		return identifierKey(&request{method: method, submitPath: path, contentType: contentType, clientIP: ip, submission: sub})
	}
	login := func(contentType, body string) (string, bool) {
		return key("POST", layout.LoginSubmitPath, "203.0.113.1", contentType, body)
	}
	plain, _ := login(jsonType, `{"method":"password","identifier":"info@mail.test"}`)
	t.Run("키에는 식별자 대신 해시가 들어간다", func(t *testing.T) {
		require.NotContains(t, plain, "info")
		require.NotContains(t, plain, "mail.test")
		require.True(t, strings.HasPrefix(plain, "POST 203.0.113.1 "), "키: %q", plain)
	})
	same := []struct{ name, contentType, body string }{
		{"대문자 식별자", jsonType, `{"method":"password","identifier":"INFO@MAIL.TEST"}`},
		{"앞뒤 공백이 있는 식별자", jsonType, `{"method":"password","identifier":"\t info@mail.test \n"}`},
		{"password_identifier", jsonType, `{"method":"password","password_identifier":"Info@Mail.Test"}`},
		{"폼의 대문자 키", formType, "method=password&Identifier=info%40mail.test"},
	}
	for _, c := range same {
		t.Run(c.name+"는 같은 키다", func(t *testing.T) {
			got, ok := login(c.contentType, c.body)
			require.True(t, ok)
			require.Equal(t, plain, got)
		})
	}
	blank, _ := login(jsonType, `{"method":"password","identifier":""}`)
	oneSlot := []struct{ name, contentType, body string }{
		{"식별자가 둘", jsonType, `{"method":"password","identifier":"a@example.com","password_identifier":"b@example.com"}`},
		{"폼 식별자가 둘", formType, "method=password&identifier=a&password_identifier=b"},
		{"ſ로 쓴 식별자 키까지 식별자가 둘", jsonType, `{"method":"password","identifier":"a@example.com","paſſword_identifier":"b@example.com"}`},
	}
	for _, c := range oneSlot {
		t.Run(c.name+"는 빈 식별자와 같은 한 칸으로 센다", func(t *testing.T) {
			got, ok := login(c.contentType, c.body)
			require.True(t, ok)
			require.Equal(t, blank, got)
			require.NotEqual(t, plain, got)
		})
	}
}

func TestIdentifierKeyNotCounted(t *testing.T) {
	key := func(method, path, ip, contentType, body string) (string, bool) {
		sub := read(t, path, contentType, body)
		return identifierKey(&request{method: method, submitPath: path, contentType: contentType, clientIP: ip, submission: sub})
	}
	login := func(contentType, body string) (string, bool) {
		return key("POST", layout.LoginSubmitPath, "203.0.113.1", contentType, body)
	}
	t.Run("가입 traits.email이 문자열이 아니면 빈 식별자와 같은 한 칸으로 센다", func(t *testing.T) {
		number, ok := key("POST", layout.RegistrationSubmitPath, "203.0.113.1", jsonType, `{"method":"password","traits":{"email":123}}`)
		require.True(t, ok)
		empty, _ := key("POST", layout.RegistrationSubmitPath, "203.0.113.1", jsonType, `{"method":"password","traits":{"email":""}}`)
		require.Equal(t, empty, number)
	})
	for _, body := range []string{`{"method":"password"}`, `{"method":"password","password":"x"}`} {
		t.Run(body+"는 식별자로 세지 않는다", func(t *testing.T) {
			_, ok := login(jsonType, body)
			require.False(t, ok, "셈")
		})
	}
	t.Run("가입 traits.email이 null이면 식별자로 세지 않는다", func(t *testing.T) {
		_, ok := key("POST", layout.RegistrationSubmitPath, "203.0.113.1", jsonType, `{"method":"password","traits":{"email":null}}`)
		require.False(t, ok, "셈")
	})
}

func TestIdentifierKeyScope(t *testing.T) {
	key := func(method, path, ip, contentType, body string) (string, bool) {
		sub := read(t, path, contentType, body)
		return identifierKey(&request{method: method, submitPath: path, contentType: contentType, clientIP: ip, submission: sub})
	}
	plain, _ := key("POST", layout.LoginSubmitPath, "203.0.113.1", jsonType, `{"method":"password","identifier":"info@mail.test"}`)
	t.Run("같은 식별자라도 제출 경로·메서드·IP가 다르면 다른 키다", func(t *testing.T) {
		recovery, _ := key("POST", layout.RecoverySubmitPath, "203.0.113.1", jsonType, `{"method":"code","email":"info@mail.test"}`)
		put, _ := key("PUT", layout.LoginSubmitPath, "203.0.113.1", jsonType, `{"method":"password","identifier":"info@mail.test"}`)
		other, _ := key("POST", layout.LoginSubmitPath, "203.0.113.2", jsonType, `{"method":"password","identifier":"info@mail.test"}`)
		require.NotEqual(t, plain, recovery, "복구 제출")
		require.NotEqual(t, plain, put, "PUT")
		require.NotEqual(t, plain, other, "다른 IP")
	})
	t.Run("설정 제출은 식별자로 세지 않는다", func(t *testing.T) {
		_, ok := key("POST", layout.SettingsSubmitPath, "203.0.113.1", jsonType, `{"method":"profile","traits":{"email":"a@b.c"}}`)
		require.False(t, ok, "셈")
	})
}
