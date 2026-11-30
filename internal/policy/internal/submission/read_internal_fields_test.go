package submission

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// wrongValues는 문자열 필드에 보내면 형식 오류인 JSON 값이다.
var wrongValues = []string{`1`, `true`, `["a"]`, `{"a":"b"}`, `null`}

func TestSubmissionWrongType(t *testing.T) {
	for _, path := range sortedPaths() {
		for _, method := range sortedMethods(path) {
			kind := submitBodies[path][method]
			for _, name := range orderedFields(kind) {
				if name == methodField {
					continue
				}
				var values []string
				switch kind.want(name) {
				case "객체":
					values = []string{`"x"`, `1`, `true`, `["a"]`, `null`}
				case "불리언":
					values = []string{`"true"`, `1`, `["a"]`, `{}`, `null`}
				default:
					values = wrongValues
				}
				for _, value := range values {
					t.Run(submitPathNames[path]+" "+method+" JSON "+name+"에 "+value+"를 보내면 형식 오류다", func(t *testing.T) {
						_, err := Read(path, jsonType, []byte(`{"method":"`+method+`","`+name+`":`+value+`}`))
						var wrong *WrongTypeError
						if name == traitsField {
							// traits가 객체가 아니면 본문의 표현 규칙으로 읽지 않는다
							require.ErrorIs(t, err, ErrUnreadable)
							return
						}
						require.ErrorAs(t, err, &wrong)
						assert.Equal(t, name, wrong.Name)
						assert.Equal(t, method, wrong.Method)
						assert.Equal(t, kind.want(name), wrong.Want)
					})
				}
			}
		}
	}
	t.Run("폼에서 객체 필드를 점 없는 키로 보내면 형식 오류다", func(t *testing.T) {
		_, err := Read(layout.RegistrationSubmitPath, formType, []byte("method=password&transient_payload=x"))
		var wrong *WrongTypeError
		require.ErrorAs(t, err, &wrong)
		require.Equal(t, "transient_payload", wrong.Name)
	})
	t.Run("method 키의 값이 문자열이 아니면 method가 없는 본문이다", func(t *testing.T) {
		for _, value := range wrongValues {
			_, err := Read(layout.LoginSubmitPath, jsonType, []byte(`{"method":`+value+`}`))
			require.ErrorIs(t, err, ErrNoMethod, "method %s", value)
		}
	})
}

func TestSubmissionUnknownField(t *testing.T) {
	cases := []struct{ name, path, contentType, body, field string }{
		{"로그인 password JSON에 traits가 있으면", layout.LoginSubmitPath, jsonType, `{"method":"password","traits":{}}`, "traits"},
		{"로그인 password JSON에 정의되지 않은 x가 있으면", layout.LoginSubmitPath, jsonType, `{"method":"password","x":1}`, "x"},
		{"가입 password 폼에 정의되지 않은 X가 있으면", layout.RegistrationSubmitPath, formType, "method=password&X=1", "X"},
		{"인증 code JSON에 password가 있으면", layout.VerificationSubmitPath, jsonType, `{"method":"code","password":"p"}`, "password"},
		{"복구 code 폼에 identifier가 있으면", layout.RecoverySubmitPath, formType, "method=code&identifier=a", "identifier"},
		{"설정 password JSON에 traits가 있으면", layout.SettingsSubmitPath, jsonType, `{"method":"password","traits":{}}`, "traits"},
		{"로그인 password 폼에 객체가 아닌 필드의 점 키가 있으면", layout.LoginSubmitPath, formType, "method=password&password.x=1", "password.x"},
		{"로그인 JSON 키의 밑줄을 빼면", layout.LoginSubmitPath, jsonType, `{"method":"password","passwordidentifier":"a"}`, "passwordidentifier"},
		{"로그인 JSON 키의 밑줄을 붙임표로 쓰면", layout.LoginSubmitPath, jsonType, `{"method":"password","password-identifier":"a"}`, "password-identifier"},
		{"로그인 JSON 키의 ss를 ß로 쓰면", layout.LoginSubmitPath, jsonType, `{"method":"password","paßword_identifier":"a"}`, "paßword_identifier"},
		{"로그인 JSON 키의 fi를 합자 ﬁ로 쓰면", layout.LoginSubmitPath, jsonType, `{"method":"password","identiﬁer":"a"}`, "identiﬁer"},
		{"로그인 폼 키의 밑줄을 빼면", layout.LoginSubmitPath, formType, "method=password&passwordidentifier=a", "passwordidentifier"},
	}
	for _, c := range cases {
		t.Run(c.name+" 정의되지 않은 필드로 읽지 않는다", func(t *testing.T) {
			_, err := Read(c.path, c.contentType, []byte(c.body))
			var unknown *UnknownFieldError
			require.ErrorAs(t, err, &unknown)
			require.Equal(t, c.field, unknown.Name)
		})
	}
}
