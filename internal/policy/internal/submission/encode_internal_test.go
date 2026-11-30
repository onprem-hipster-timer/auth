package submission

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// sampleJSON은 필드 name에 넣는 JSON 값이다.
func sampleJSON(kind *submitBody, method, name string) string {
	switch {
	case name == methodField:
		return `"` + method + `"`
	case kind.objects[name]:
		return `{"n":12345678901234567890123,"f":1.50,"z":null,"s":"é"}`
	case kind.want(name) == "불리언":
		return `false`
	}
	return `""`
}

func TestSubmissionAllFields(t *testing.T) {
	for _, path := range sortedPaths() {
		for _, method := range sortedMethods(path) {
			kind := submitBodies[path][method]
			fields := orderedFields(kind)
			t.Run(submitPathNames[path]+" "+method+" JSON에 모든 필드를 대문자 키로 거꾸로 보내면 정의된 이름과 필드 순서로 값을 그대로 쓴다", func(t *testing.T) {
				var sent, want []string
				for i := len(fields) - 1; i >= 0; i-- {
					sent = append(sent, `"`+strings.ToUpper(fields[i])+`":`+sampleJSON(kind, method, fields[i]))
				}
				for _, name := range fields {
					want = append(want, `"`+name+`":`+sampleJSON(kind, method, name))
				}
				first := read(t, path, jsonType, "{"+strings.Join(sent, ",")+"}")
				got, err := first.Encode()
				require.NoError(t, err)
				require.Equal(t, "{"+strings.Join(want, ",")+"}", string(got))
				second := read(t, path, jsonType, string(got))
				require.Equal(t, first.value.Interface(), second.value.Interface(), "다시 읽은 값")
				again, err := second.Encode()
				require.NoError(t, err)
				require.Equal(t, got, again)
			})
			t.Run(submitPathNames[path]+" "+method+" 폼에 모든 필드를 대문자 키로 보내면 정의된 이름으로 키를 정렬해 값을 그대로 쓴다", func(t *testing.T) {
				sent, want := url.Values{}, url.Values{}
				for _, name := range fields {
					key, value := name, "v "+name
					switch {
					case name == methodField:
						value = method
					case kind.objects[name]:
						key = name + ".Key"
					}
					sent.Set(strings.ToUpper(key[:1])+key[1:], value)
					want.Set(key, value)
				}
				first := read(t, path, formType, sent.Encode())
				got, err := first.Encode()
				require.NoError(t, err)
				require.Equal(t, want.Encode(), string(got))
				second := read(t, path, formType, string(got))
				require.Equal(t, first.formFields, second.formFields, "다시 읽은 값")
			})
		}
	}
}

// encodeCase는 제출 경로 path의 본문 body와 다시 만든 본문 want다.
type encodeCase struct{ name, path, contentType, body, want string }

// assertEncoded는 c.body를 읽어 다시 만든 본문이 c.want이고, c.want를 다시 읽어 만든 본문도 c.want인지 확인한다.
func assertEncoded(t *testing.T, c encodeCase) {
	t.Helper()
	got, err := read(t, c.path, c.contentType, c.body).Encode()
	require.NoError(t, err)
	require.Equal(t, c.want, string(got))
	again, err := read(t, c.path, c.contentType, c.want).Encode()
	require.NoError(t, err)
	require.Equal(t, c.want, string(again), "다시 읽어 쓴 본문")
}

func TestSubmissionCanonical(t *testing.T) {
	cases := []encodeCase{
		{"로그인 password JSON", layout.LoginSubmitPath, jsonType,
			`{"Password":"p","IDENTIFIER":"a@b.c","method":"password","csrf_token":"t"}`,
			`{"csrf_token":"t","identifier":"a@b.c","method":"password","password":"p"}`},
		{"로그인 password 폼", layout.LoginSubmitPath, formType,
			"password=p&Identifier=a%40b.c&method=password", "identifier=a%40b.c&method=password&password=p"},
		{"로그인 code JSON", layout.LoginSubmitPath, jsonType,
			`{"method":"code","identifier":"a@b.c","csrf_token":"t","resend":""}`,
			`{"csrf_token":"t","identifier":"a@b.c","method":"code","resend":""}`},
		{"로그인 oidc JSON", layout.LoginSubmitPath, jsonType,
			`{"provider":"x","method":"oidc","upstream_parameters":{"login_hint":"a","prompt":null}}`,
			`{"method":"oidc","provider":"x","upstream_parameters":{"login_hint":"a","prompt":null}}`},
		{"가입 password JSON", layout.RegistrationSubmitPath, jsonType,
			`{"traits":{"name":"홍","email":"a@b.c"},"password":"p","method":"password"}`,
			`{"method":"password","password":"p","traits":{"name":"홍","email":"a@b.c"}}`},
		{"가입 password 폼", layout.RegistrationSubmitPath, formType,
			"traits.name=%ED%99%8D&password=p&method=password&Traits.email=a%40b.c",
			"method=password&password=p&traits.email=a%40b.c&traits.name=%ED%99%8D"},
		{"가입 code JSON", layout.RegistrationSubmitPath, jsonType,
			`{"method":"code","code":"123456","traits":{"email":"a@b.c"}}`,
			`{"code":"123456","method":"code","traits":{"email":"a@b.c"}}`},
		{"가입 profile JSON", layout.RegistrationSubmitPath, jsonType,
			`{"screen":"credential-selection","method":"profile","traits":{"email":"a@b.c"}}`,
			`{"method":"profile","screen":"credential-selection","traits":{"email":"a@b.c"}}`},
		{"설정 password JSON", layout.SettingsSubmitPath, jsonType,
			`{"password":"p","Method":"password"}`, `{"method":"password","password":"p"}`},
		{"설정 profile 폼", layout.SettingsSubmitPath, formType,
			"traits.name=n&method=profile&csrf_token=t", "csrf_token=t&method=profile&traits.name=n"},
		{"인증 code JSON", layout.VerificationSubmitPath, jsonType,
			`{"email":"a@b.c","method":"code"}`, `{"email":"a@b.c","method":"code"}`},
		{"복구 code 폼", layout.RecoverySubmitPath, formType,
			"method=code&code=123456", "code=123456&method=code"},
	}
	for _, c := range cases {
		t.Run(c.name+" 본문은 정의된 이름과 정해진 순서로 쓴다", func(t *testing.T) { assertEncoded(t, c) })
	}
}

func TestSubmissionPresence(t *testing.T) {
	cases := []encodeCase{
		{"로그인 password에 password를 보내지 않으면 password 없이 쓴다", layout.LoginSubmitPath, jsonType,
			`{"method":"password","identifier":"a@b.c"}`, `{"identifier":"a@b.c","method":"password"}`},
		{"로그인 password의 빈 password는 빈 값 그대로 쓴다", layout.LoginSubmitPath, jsonType,
			`{"method":"password","identifier":"","password":""}`, `{"identifier":"","method":"password","password":""}`},
		{"가입 password에 traits가 없으면 traits 없이 쓴다", layout.RegistrationSubmitPath, jsonType,
			`{"method":"password"}`, `{"method":"password"}`},
		{"가입 password의 빈 traits는 빈 객체 그대로 쓴다", layout.RegistrationSubmitPath, jsonType,
			`{"method":"password","traits":{}}`, `{"method":"password","traits":{}}`},
		{"설정 lookup_secret의 false 값은 false 그대로 쓴다", layout.SettingsSubmitPath, jsonType,
			`{"method":"lookup_secret","lookup_secret_confirm":false}`, `{"lookup_secret_confirm":false,"method":"lookup_secret"}`},
		{"폼의 빈 값은 빈 값 그대로 쓴다", layout.LoginSubmitPath, formType,
			"method=password&identifier=&password", "identifier=&method=password&password="},
		{"폼의 불리언 필드는 받은 글자 그대로 쓴다", layout.SettingsSubmitPath, formType,
			"method=lookup_secret&lookup_secret_confirm=yes", "lookup_secret_confirm=yes&method=lookup_secret"},
		{"객체 필드 안의 큰 정수·소수·null·이스케이프는 받은 표기대로 쓴다", layout.RegistrationSubmitPath, jsonType,
			`{"method":"password","transient_payload":{"a":{"n":12345678901234567890123,"z":null},"f":0.10,"s":"é\ud800<&>"}}`,
			`{"method":"password","transient_payload":{"a":{"n":12345678901234567890123,"z":null},"f":0.10,"s":"é\ud800<&>"}}`},
		{"객체 필드 안의 빈칸은 빼고 쓴다", layout.RegistrationSubmitPath, jsonType,
			`{"method":"password","traits":{ "email" : "a@b.c" }}`, `{"method":"password","traits":{"email":"a@b.c"}}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { assertEncoded(t, c) })
	}
}
