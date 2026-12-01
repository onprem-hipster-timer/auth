package submission

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const (
	formType      = "application/x-www-form-urlencoded"
	jsonType      = "application/json"
	multipartType = "multipart/form-data; boundary=b0"
)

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

// orderedFields는 제출 본문 타입이 받는 필드 이름을 구조체 필드 순서대로 둔 것이다.
func orderedFields(kind *submitBody) []string {
	names := make([]string, kind.typ.NumField())
	for name, i := range kind.fields {
		names[i] = name
	}
	return slices.DeleteFunc(names, func(name string) bool { return name == "" })
}

// read는 제출 경로 path의 본문 body를 읽은 제출이다. 읽지 못하면 테스트가 실패한다.
func read(t *testing.T, path, contentType, body string) *Submission {
	t.Helper()
	sub, err := Read(path, contentType, []byte(body))
	require.NoError(t, err, "%s %q", path, body)
	return sub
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
				_, err := Read(path, c.contentType, []byte(c.body))
				require.ErrorIs(t, err, ErrNoMethod)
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
			_, err := Read(layout.RegistrationSubmitPath, b.contentType, []byte(b.body))
			require.ErrorIs(t, err, ErrUnreadable, "%q %q", b.contentType, b.body)
		})
	}
	for _, b := range acceptedBodies {
		t.Run(b.name+" 읽을 수 있는 본문이다", func(t *testing.T) {
			read(t, layout.RegistrationSubmitPath, b.contentType, b.body)
		})
	}
}
