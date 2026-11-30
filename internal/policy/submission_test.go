package policy

import (
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const multipartType = "multipart/form-data; boundary=b0"

// 제출 경로 이름. 테스트 이름에 쓴다.
var submitPathNames = map[string]string{
	layout.LoginSubmitPath:        "로그인",
	layout.RegistrationSubmitPath: "가입",
	layout.SettingsSubmitPath:     "설정 변경",
	layout.VerificationSubmitPath: "인증",
	layout.RecoverySubmitPath:     "복구",
}

// sortedPaths는 submitBodies의 제출 경로를 정렬한 것이다.
func sortedPaths() []string {
	var paths []string
	for path := range submitBodies {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

// sortedMethods는 path의 method를 정렬한 것이다.
func sortedMethods(path string) []string {
	var methods []string
	for method := range submitBodies[path] {
		methods = append(methods, method)
	}
	slices.Sort(methods)
	return methods
}

// orderedFields는 제출 본문 타입의 필드 이름을 구조체 필드 순서대로 둔 것이다.
func orderedFields(kind *submitBody) []string {
	names := make([]string, kind.typ.NumField())
	for name, i := range kind.fields {
		names[i] = name
	}
	return names
}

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
				got, err := first.encode()
				require.NoError(t, err)
				require.Equal(t, "{"+strings.Join(want, ",")+"}", string(got))
				second := read(t, path, jsonType, string(got))
				require.Equal(t, first.value.Interface(), second.value.Interface(), "다시 읽은 값")
				again, err := second.encode()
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
				got, err := first.encode()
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
	got, err := read(t, c.path, c.contentType, c.body).encode()
	require.NoError(t, err)
	require.Equal(t, c.want, string(got))
	again, err := read(t, c.path, c.contentType, c.want).encode()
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
						_, err := readSubmission(path, jsonType, []byte(`{"method":"`+method+`","`+name+`":`+value+`}`))
						var wrong *wrongTypeError
						if name == traitsField {
							// traits가 객체가 아니면 본문의 표현 규칙으로 읽지 않는다
							require.ErrorIs(t, err, errUnreadable)
							return
						}
						require.ErrorAs(t, err, &wrong)
						assert.Equal(t, name, wrong.name)
						assert.Equal(t, method, wrong.method)
						assert.Equal(t, kind.want(name), wrong.want)
					})
				}
			}
		}
	}
	t.Run("폼에서 객체 필드를 점 없는 키로 보내면 형식 오류다", func(t *testing.T) {
		_, err := readSubmission(layout.RegistrationSubmitPath, formType, []byte("method=password&transient_payload=x"))
		var wrong *wrongTypeError
		require.ErrorAs(t, err, &wrong)
		require.Equal(t, "transient_payload", wrong.name)
	})
	t.Run("method 키의 값이 문자열이 아니면 method가 없는 본문이다", func(t *testing.T) {
		for _, value := range wrongValues {
			_, err := readSubmission(layout.LoginSubmitPath, jsonType, []byte(`{"method":`+value+`}`))
			require.ErrorIs(t, err, errNoMethod, "method %s", value)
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
			_, err := readSubmission(c.path, c.contentType, []byte(c.body))
			var unknown *unknownFieldError
			require.ErrorAs(t, err, &unknown)
			require.Equal(t, c.field, unknown.name)
		})
	}
}

func TestSubmissionMethod(t *testing.T) {
	for _, path := range []string{layout.LoginSubmitPath, layout.RegistrationSubmitPath, layout.VerificationSubmitPath, layout.RecoverySubmitPath} {
		for _, c := range []struct{ name, contentType, body string }{
			{"JSON method가 없으면", jsonType, `{"password":"p"}`},
			{"JSON method가 문자열이 아니면", jsonType, `{"method":["password"]}`},
			{"JSON method가 명세에 없는 값이면", jsonType, `{"method":"unknown"}`},
			{"JSON method 값의 대소문자가 다르면", jsonType, `{"method":"Password"}`},
			{"폼 method가 없으면", formType, "password=p"},
			{"폼 method가 명세에 없는 값이면", formType, "method=unknown"},
			{"빈 폼이면", formType, ""},
		} {
			t.Run(submitPathNames[path]+" "+c.name+" method가 없는 본문이다", func(t *testing.T) {
				_, err := readSubmission(path, c.contentType, []byte(c.body))
				require.ErrorIs(t, err, errNoMethod)
			})
		}
	}
	for _, c := range []struct{ name, contentType, body string }{
		{"JSON method가 없어도", jsonType, `{"password":"p","x":1}`},
		{"JSON method가 문자열이 아니어도", jsonType, `{"method":["password"]}`},
		{"폼 method가 명세에 없는 값이어도", formType, "method=unknown&x=1"},
		{"빈 폼이어도", formType, ""},
	} {
		t.Run("설정 변경 "+c.name+" 읽고 method를 빈 값으로 둔다", func(t *testing.T) {
			sub := read(t, layout.SettingsSubmitPath, c.contentType, c.body)
			require.Empty(t, sub.method)
			require.Nil(t, sub.body)
		})
	}
	t.Run("명세의 모든 method를 받는다", func(t *testing.T) {
		for _, path := range sortedPaths() {
			for _, method := range sortedMethods(path) {
				require.Equal(t, method, read(t, path, jsonType, `{"method":"`+method+`"}`).method)
			}
		}
	})
}

// refusedBodies는 가입 제출에서 본문의 표현 규칙으로 읽지 않는 본문이다.
var refusedBodies = []struct{ name, body, contentType string }{
	{"JSON 최상위 키에 점이 있으면", `{"method":"password","traits.email":"a@example.com"}`, jsonType},
	{"JSON traits가 문자열이면", `{"method":"password","traits":"{\"email\":\"a@example.com\"}"}`, jsonType},
	{"JSON 대문자 Traits가 문자열이면", `{"method":"password","Traits":"{}"}`, jsonType},
	{"JSON traits가 배열이면", `{"method":"password","traits":["a@example.com"]}`, jsonType},
	{"JSON traits가 null이면", `{"method":"password","traits":null}`, jsonType},
	{"JSON 키가 겹치면", `{"method":"password","method":"password"}`, jsonType},
	{"JSON 키가 대소문자만 달리 겹치면", `{"method":"password","Method":"password"}`, jsonType},
	{"JSON traits 안의 키가 대소문자만 달리 겹치면", `{"method":"password","traits":{"email":"a@b.c","Email":"d@e.f"}}`, jsonType},
	{"JSON 객체 필드 안 배열 속 객체의 키가 겹치면", `{"method":"password","transient_payload":{"x":[{"a":1,"A":2}]}}`, jsonType},
	{"JSON이 배열이면", `[{"method":"password"}]`, jsonType},
	{"JSON이 문자열이면", `"password"`, jsonType},
	{"JSON이 깨지면", `{"method":"password"`, jsonType},
	{"JSON 뒤에 값이 더 있으면", `{"method":"password"} {}`, jsonType},
	{"JSON이 너무 깊게 중첩되면", `{"transient_payload":{"x":` + strings.Repeat("[", 100000) + strings.Repeat("]", 100000) + `}}`, jsonType},
	{"JSON 본문이 비면", ``, jsonType},
	{"JSON 본문이 UTF-8이 아니면", "{\"method\":\"password\",\"password\":\"\xff\"}", jsonType},
	{"JSON 수가 float64 범위를 넘으면", `{"method":"password","transient_payload":{"x":1e400}}`, jsonType},
	{"JSON에 NaN이 있으면", `{"method":"password","transient_payload":{"x":NaN}}`, jsonType},
	{"폼에 traits 필드가 있으면", "method=password&traits=%7B%22email%22%3A%22a%40example.com%22%7D", formType},
	{"폼에 대문자 TRAITS 필드가 있으면", "method=password&TRAITS=%7B%7D", formType},
	{"폼에 퍼센트 인코딩한 traits 필드가 있으면", "method=password&%74raits=%7B%7D", formType},
	{"폼에 값 없는 traits 필드가 있으면", "method=password&traits", formType},
	{"폼 키가 겹치면", "method=password&method=password", formType},
	{"폼 키가 대소문자만 달리 겹치면", "method=password&Method=password", formType},
	{"폼 traits 하위 키가 겹치면", "method=password&traits.email=a&traits.email=b", formType},
	{"폼 본문이 UTF-8이 아니면", "method=password&password=\xff", formType},
	{"폼에 잘못된 퍼센트 인코딩이 있으면", "method=password&password=%zz", formType},
	{"폼에 세미콜론이 있으면", "method=password;password=1", formType},
	{"multipart 본문이면", "--b0\r\nContent-Disposition: form-data; name=\"method\"\r\n\r\npassword\r\n--b0--\r\n", multipartType},
	{"Content-Type이 text/plain이면", `{"method":"password"}`, "text/plain"},
	{"Content-Type이 application/octet-stream이면", `{"method":"password"}`, "application/octet-stream"},
	{"Content-Type이 없으면", `{"method":"password"}`, ""},
	{"Content-Type이 +json 접미사 타입이면", `{"method":"password"}`, "application/merge-patch+json"},
	{"Content-Type에 미디어 타입이 둘이면", `{"method":"password"}`, "application/json, application/x-www-form-urlencoded"},
}

// acceptedBodies는 가입 제출에서 읽는 본문이다.
var acceptedBodies = []struct{ name, body, contentType string }{
	{"JSON traits가 객체면", `{"method":"password","traits":{"email":"a@example.com","name":"A"}}`, jsonType},
	{"JSON Content-Type에 charset이 있으면", `{"method":"password"}`, "application/json; charset=utf-8"},
	{"JSON Content-Type이 대소문자가 섞이고 앞뒤에 공백이 있으면", `{"method":"password"}`, " Application/JSON "},
	{"JSON Content-Type의 매개변수를 읽을 수 없어도", `{"method":"password"}`, "application/json; charset"},
	{"JSON traits 안 키에 점이 있어도", `{"method":"password","traits":{"a.b":"c"}}`, jsonType},
	{"JSON에 짝 없는 서로게이트 이스케이프가 있어도", `{"method":"password","password":"\ud800"}`, jsonType},
	{"폼에 traits.email 필드가 있으면", "method=password&traits.email=a%40example.com&traits.name=A", formType},
	{"폼 Content-Type에 charset이 있으면", "method=password&password=p", "application/x-www-form-urlencoded; charset=UTF-8"},
	{"폼 Content-Type이 대소문자가 섞여 있으면", "method=password", "Application/X-WWW-Form-Urlencoded"},
	{"폼에 빈 조각이 있어도", "&method=password&&", formType},
}

func TestReadSubmissionRepresentation(t *testing.T) {
	for _, b := range refusedBodies {
		t.Run(b.name+" 읽을 수 없는 본문이다", func(t *testing.T) {
			_, err := readSubmission(layout.RegistrationSubmitPath, b.contentType, []byte(b.body))
			require.ErrorIs(t, err, errUnreadable, "%q %q", b.contentType, b.body)
		})
	}
	for _, b := range acceptedBodies {
		t.Run(b.name+" 읽을 수 있는 본문이다", func(t *testing.T) {
			read(t, layout.RegistrationSubmitPath, b.contentType, b.body)
		})
	}
}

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
