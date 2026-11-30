package policy

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// 제출 경로마다 시험 본문에 쓰는 method.
var testMethods = map[string]string{
	layout.LoginSubmitPath:        "password",
	layout.RegistrationSubmitPath: "password",
	layout.SettingsSubmitPath:     "profile",
	layout.VerificationSubmitPath: "code",
	layout.RecoverySubmitPath:     "code",
}

// read는 제출 경로 path의 본문 body를 읽은 제출이다. 읽지 못하면 테스트가 실패한다.
func read(t *testing.T, path, contentType, body string) *submission.Submission {
	t.Helper()
	sub, err := submission.Read(path, contentType, []byte(body))
	require.NoError(t, err, "%s %q", path, body)
	return sub
}

// 제출 경로와 식별자 자리. 폼 키는 점으로 이은 경로다.
var identifierFields = []struct {
	path string
	keys []string
}{
	{layout.LoginSubmitPath, []string{"identifier"}},
	{layout.LoginSubmitPath, []string{"password_identifier"}},
	{layout.RegistrationSubmitPath, []string{"traits", "email"}},
	{layout.VerificationSubmitPath, []string{"email"}},
	{layout.RecoverySubmitPath, []string{"email"}},
}

// jsonWith는 path의 method와 keys 자리에 JSON 값 value를 둔 본문이다.
func jsonWith(path string, keys []string, value string) string {
	method := `{"method":"` + testMethods[path] + `","`
	if len(keys) == 1 {
		return method + keys[0] + `":` + value + `}`
	}
	return method + keys[0] + `":{"` + keys[1] + `":` + value + `}}`
}

// formWith는 path의 method와 field 필드에 퍼센트 인코딩한 값 value를 둔 폼 본문이다.
func formWith(path, field, value string) string {
	return "method=" + testMethods[path] + "&" + field + "=" + value
}

func TestIdentifierRefusedNonASCII(t *testing.T) {
	nonASCII := map[string]string{
		"전각 글자":           "ｍember@example.com",
		"전각 @":            "member＠example.com",
		"점 있는 대문자 I":      "İnfo@example.com",
		"앞의 줄바꿈 없는 공백":    " member@example.com",
		"뒤의 전각 공백":        "member@example.com　",
		"로컬 부분의 악센트 글자":   "mémber@example.com",
		"도메인 부분의 움라우트 글자": "member@exämple.com",
	}
	for _, f := range identifierFields {
		field := strings.Join(f.keys, ".")
		for name, value := range nonASCII {
			t.Run(f.path+" JSON "+field+"에 "+name+"가 있으면 거절한다", func(t *testing.T) {
				body := jsonWith(f.path, f.keys, `"`+value+`"`)
				require.True(t, identifierRefused(f.path, read(t, f.path, jsonType, body)), "넘김: %s", body)
			})
			t.Run(f.path+" 폼 "+field+"에 "+name+"가 있으면 거절한다", func(t *testing.T) {
				body := formWith(f.path, field, strings.ReplaceAll(value, "@", "%40"))
				require.True(t, identifierRefused(f.path, read(t, f.path, formType, body)), "넘김: %s", body)
			})
		}
	}
}

func TestIdentifierRefusedSurrogate(t *testing.T) {
	for _, f := range identifierFields {
		field := strings.Join(f.keys, ".")
		t.Run(f.path+" JSON "+field+"에 짝 없는 서로게이트 이스케이프가 있으면 거절한다", func(t *testing.T) {
			sub := read(t, f.path, jsonType, jsonWith(f.path, f.keys, `"member\ud800@example.com"`))
			require.True(t, identifierRefused(f.path, sub), "넘김")
		})
		t.Run(f.path+" 폼 "+field+"에 서로게이트를 UTF-8로 인코딩한 값이 있으면 거절한다", func(t *testing.T) {
			sub := read(t, f.path, formType, formWith(f.path, field, "member%ED%A0%80%40example.com"))
			require.True(t, identifierRefused(f.path, sub), "넘김")
		})
	}
}

func TestIdentifierRefusedPassed(t *testing.T) {
	for _, f := range identifierFields {
		field := strings.Join(f.keys, ".")
		for _, value := range []string{"member@example.com", "\tMember@Example.COM \n", "x+tag@sub.example.com", ""} {
			t.Run(f.path+" "+field+"이 ASCII "+value+"면 넘긴다", func(t *testing.T) {
				escaped := strings.NewReplacer("\t", `\t`, "\n", `\n`).Replace(value)
				require.False(t, identifierRefused(f.path, read(t, f.path, jsonType, jsonWith(f.path, f.keys, `"`+escaped+`"`))), "JSON을 거절함")
				require.False(t, identifierRefused(f.path, read(t, f.path, formType, formWith(f.path, field, value))), "폼을 거절함")
			})
		}
	}
	for _, value := range []string{`123`, `true`, `null`, `["mémber@example.com"]`, `{"address":"mémber@example.com"}`} {
		t.Run("가입 JSON traits.email이 문자열이 아닌 "+value+"면 넘긴다", func(t *testing.T) {
			path := layout.RegistrationSubmitPath
			require.False(t, identifierRefused(path, read(t, path, jsonType, jsonWith(path, []string{"traits", "email"}, value))), "거절함")
		})
	}
}

func TestIdentifierRefusedKeys(t *testing.T) {
	cases := []struct {
		name, path, contentType, body string
		refused                       bool
	}{
		{"로그인 JSON 식별자 키가 대문자여도 식별자로 보고 거절한다", layout.LoginSubmitPath, jsonType, `{"method":"password","IDENTIFIER":"mémber@example.com"}`, true},
		{"로그인 JSON 식별자 키의 s를 ſ로 써도 식별자로 보고 거절한다", layout.LoginSubmitPath, jsonType, `{"method":"password","paſsword_identifier":"mémber@example.com"}`, true},
		{"로그인 폼 식별자 키가 대문자여도 식별자로 보고 거절한다", layout.LoginSubmitPath, formType, "method=password&Identifier=m%C3%A9mber", true},
		{"로그인 폼 식별자 키의 s를 ſ로 써도 식별자로 보고 거절한다", layout.LoginSubmitPath, formType, "method=password&pa%C5%BFsword_identifier=m%C3%A9mber", true},
		{"가입 JSON traits·email 키가 대문자여도 식별자로 보고 거절한다", layout.RegistrationSubmitPath, jsonType, `{"method":"password","Traits":{"EMAIL":"mémber@example.com"}}`, true},
		{"가입 폼 traits.email 키가 대문자여도 식별자로 보고 거절한다", layout.RegistrationSubmitPath, formType, "method=password&TRAITS.Email=m%C3%A9mber", true},
		{"로그인 식별자가 identifier와 password_identifier 둘이면 거절하지 않는다", layout.LoginSubmitPath, jsonType, `{"method":"password","identifier":"mémber@example.com","password_identifier":"mémber@example.com"}`, false},
		{"로그인 폼 식별자가 identifier와 password_identifier 둘이면 거절하지 않는다", layout.LoginSubmitPath, formType, "method=password&identifier=m%C3%A9mber&password_identifier=m%C3%A9mber", false},
		{"가입 JSON traits가 없으면 거절하지 않는다", layout.RegistrationSubmitPath, jsonType, `{"method":"password"}`, false},
		{"설정 제출의 식별자 모양 값은 보지 않는다", layout.SettingsSubmitPath, jsonType, `{"method":"profile","traits":{"email":"mémber@example.com"}}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.refused, identifierRefused(c.path, read(t, c.path, c.contentType, c.body)))
		})
	}
	t.Run("검사하지 않는 경로는 보지 않는다", func(t *testing.T) {
		sub := read(t, layout.LoginSubmitPath, jsonType, `{"method":"password","identifier":"mémber@example.com"}`)
		require.False(t, identifierRefused("/self-service/login/api", sub))
	})
}

func TestNormalizeIdentifier(t *testing.T) {
	cases := []struct{ name, value, want string }{
		{"대문자는 소문자로 바꾼다", "Member@Example.COM", "member@example.com"},
		{"앞뒤의 ASCII 공백 여섯 가지를 뗀다", " \t\n\v\f\rmember@example.com\r\f\v\n\t ", "member@example.com"},
		{"U+001C~U+001F는 떼지 않는다", "\x1cmember@example.com\x1f", "\x1cmember@example.com\x1f"},
		{"가운데 공백은 남긴다", "mem ber@example.com", "mem ber@example.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, normalizeIdentifier(c.value), "normalizeIdentifier(%q)", c.value)
		})
	}
}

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

func TestIdentifierNotString(t *testing.T) {
	for _, f := range identifierFields {
		if f.path == layout.RegistrationSubmitPath {
			continue // traits는 내용을 보지 않고 넘기는 객체다(TestIdentifierRefusedPassed)
		}
		for _, value := range []string{`123`, `true`, `null`, `["a@example.com"]`, `{"address":"a@example.com"}`} {
			t.Run(f.path+" JSON "+f.keys[0]+"이 문자열이 아닌 "+value+"면 형식 오류로 읽지 않는다", func(t *testing.T) {
				_, err := submission.Read(f.path, jsonType, []byte(jsonWith(f.path, f.keys, value)))
				var wrong *submission.WrongTypeError
				require.ErrorAs(t, err, &wrong)
				require.Equal(t, f.keys[0], wrong.Name)
				require.Equal(t, "문자열", wrong.Want)
			})
		}
	}
}
