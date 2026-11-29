package policy

import (
	"strings"
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

const multipartType = "multipart/form-data; boundary=b0"

var refusedBodies = []struct{ name, body, contentType string }{
	{"JSON 최상위 키에 점이 있으면", `{"method":"password","traits.email":"a@example.com"}`, jsonType},
	{"JSON 최상위의 다른 키에 점이 있으면", `{"method":"password","transient_payload.x":"1"}`, jsonType},
	{"JSON traits가 문자열이면", `{"method":"password","traits":"{\"email\":\"a@example.com\"}"}`, jsonType},
	{"JSON 대문자 Traits가 문자열이면", `{"method":"password","Traits":"{}"}`, jsonType},
	{"JSON traits가 배열이면", `{"method":"password","traits":["a@example.com"]}`, jsonType},
	{"JSON traits가 null이면", `{"method":"password","traits":null}`, jsonType},
	{"JSON 키가 겹치면", `{"method":"password","method":"password"}`, jsonType},
	{"JSON 키가 대소문자만 달리 겹치면", `{"method":"password","Method":"password"}`, jsonType},
	{"JSON traits 안의 키가 대소문자만 달리 겹치면", `{"method":"password","traits":{"email":"a@b.c","Email":"d@e.f"}}`, jsonType},
	{"JSON 배열 안 객체의 키가 겹치면", `{"method":"password","x":[{"a":1,"A":2}]}`, jsonType},
	{"JSON이 배열이면", `[{"method":"password"}]`, jsonType},
	{"JSON이 문자열이면", `"password"`, jsonType},
	{"JSON이 깨지면", `{"method":"password"`, jsonType},
	{"JSON 뒤에 값이 더 있으면", `{"method":"password"} {}`, jsonType},
	{"JSON이 너무 깊게 중첩되면", `{"x":` + strings.Repeat("[", 100000) + strings.Repeat("]", 100000) + `}`, jsonType},
	{"JSON 본문이 비면", ``, jsonType},
	{"JSON 본문이 UTF-8이 아니면", "{\"method\":\"password\",\"x\":\"\xff\"}", jsonType},
	{"JSON 수가 float64 범위를 넘으면", `{"method":"password","x":1e400}`, jsonType},
	{"JSON에 NaN이 있으면", `{"method":"password","x":NaN}`, jsonType},
	{"폼에 traits 필드가 있으면", "method=password&traits=%7B%22email%22%3A%22a%40example.com%22%7D", formType},
	{"폼에 대문자 TRAITS 필드가 있으면", "method=password&TRAITS=%7B%7D", formType},
	{"폼에 퍼센트 인코딩한 traits 필드가 있으면", "method=password&%74raits=%7B%7D", formType},
	{"폼에 값 없는 traits 필드가 있으면", "method=password&traits", formType},
	{"폼 키가 겹치면", "method=password&method=password", formType},
	{"폼 키가 대소문자만 달리 겹치면", "method=password&Method=password", formType},
	{"폼 본문이 UTF-8이 아니면", "method=password&x=\xff", formType},
	{"폼에 잘못된 퍼센트 인코딩이 있으면", "method=password&x=%zz", formType},
	{"폼에 세미콜론이 있으면", "method=password;x=1", formType},
	{"multipart 본문이면", "--b0\r\nContent-Disposition: form-data; name=\"method\"\r\n\r\npassword\r\n--b0--\r\n", multipartType},
	{"Content-Type이 text/plain이면", `{"method":"password"}`, "text/plain"},
	{"Content-Type이 application/octet-stream이면", `{"method":"password"}`, "application/octet-stream"},
	{"Content-Type이 없으면", `{"method":"password"}`, ""},
	{"Content-Type이 +json 접미사 타입이면", `{"method":"password"}`, "application/merge-patch+json"},
	{"Content-Type에 미디어 타입이 둘이면", `{"method":"password"}`, "application/json, application/x-www-form-urlencoded"},
}

var acceptedBodies = []struct{ name, body, contentType string }{
	{"JSON traits가 객체면", `{"method":"password","traits":{"email":"a@example.com","name":"A"}}`, jsonType},
	{"JSON에 traits가 없으면", `{"method":"code","email":"a@example.com"}`, jsonType},
	{"JSON Content-Type에 charset이 있으면", `{"method":"password"}`, "application/json; charset=utf-8"},
	{"JSON Content-Type이 대소문자가 섞이고 앞뒤에 공백이 있으면", `{"method":"password"}`, " Application/JSON "},
	{"JSON Content-Type의 매개변수를 읽을 수 없어도", `{"method":"password"}`, "application/json; charset"},
	{"JSON 객체 안 키에 점이 있어도", `{"method":"password","traits":{"a.b":"c"}}`, jsonType},
	{"JSON에 짝 없는 서로게이트 이스케이프가 있어도", `{"method":"password","x":"\ud800"}`, jsonType},
	{"폼에 traits.email 필드가 있으면", "method=password&traits.email=a%40example.com&traits.name=A", formType},
	{"폼 Content-Type에 charset이 있으면", "method=code&email=a%40example.com", "application/x-www-form-urlencoded; charset=UTF-8"},
	{"폼 Content-Type이 대소문자가 섞여 있으면", "method=password", "Application/X-WWW-Form-Urlencoded"},
	{"폼 본문이 비면", "", formType},
	{"폼에 빈 조각이 있어도", "&method=password&&", formType},
}

func TestReadableBody(t *testing.T) {
	for _, b := range refusedBodies {
		t.Run(b.name+" 읽을 수 없는 본문이다", func(t *testing.T) {
			if readableBody(b.contentType, []byte(b.body)) {
				t.Fatalf("읽을 수 있다고 함: %q %q", b.contentType, b.body)
			}
		})
	}
	for _, b := range acceptedBodies {
		t.Run(b.name+" 읽을 수 있는 본문이다", func(t *testing.T) {
			if !readableBody(b.contentType, []byte(b.body)) {
				t.Fatalf("읽을 수 없다고 함: %q %q", b.contentType, b.body)
			}
		})
	}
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

// jsonWith는 keys 자리에 JSON 값 value를 둔 본문이다.
func jsonWith(keys []string, value string) string {
	if len(keys) == 1 {
		return `{"method":"password","` + keys[0] + `":` + value + `}`
	}
	return `{"method":"password","` + keys[0] + `":{"` + keys[1] + `":` + value + `}}`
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
				body := jsonWith(f.keys, `"`+value+`"`)
				if !identifierRefused(f.path, jsonType, []byte(body)) {
					t.Fatalf("넘김: %s", body)
				}
			})
			t.Run(f.path+" 폼 "+field+"에 "+name+"가 있으면 거절한다", func(t *testing.T) {
				body := "method=password&" + field + "=" + strings.ReplaceAll(value, "@", "%40")
				if !identifierRefused(f.path, formType, []byte(body)) {
					t.Fatalf("넘김: %s", body)
				}
			})
		}
	}
}

func TestIdentifierRefusedSurrogate(t *testing.T) {
	for _, f := range identifierFields {
		field := strings.Join(f.keys, ".")
		t.Run(f.path+" JSON "+field+"에 짝 없는 서로게이트 이스케이프가 있으면 거절한다", func(t *testing.T) {
			if !identifierRefused(f.path, jsonType, []byte(jsonWith(f.keys, `"member\ud800@example.com"`))) {
				t.Fatal("넘김")
			}
		})
		t.Run(f.path+" 폼 "+field+"에 서로게이트를 UTF-8로 인코딩한 값이 있으면 거절한다", func(t *testing.T) {
			if !identifierRefused(f.path, formType, []byte(field+"=member%ED%A0%80%40example.com")) {
				t.Fatal("넘김")
			}
		})
	}
}

func TestIdentifierRefusedPassed(t *testing.T) {
	for _, f := range identifierFields {
		field := strings.Join(f.keys, ".")
		for _, value := range []string{"member@example.com", "\tMember@Example.COM \n", "x+tag@sub.example.com", ""} {
			t.Run(f.path+" "+field+"이 ASCII "+value+"면 넘긴다", func(t *testing.T) {
				if identifierRefused(f.path, jsonType, []byte(jsonWith(f.keys, `"`+strings.NewReplacer("\t", `\t`, "\n", `\n`).Replace(value)+`"`))) ||
					identifierRefused(f.path, formType, []byte("method=password&"+field+"="+value)) {
					t.Fatal("거절함")
				}
			})
		}
		for _, value := range []string{`123`, `true`, `null`, `["mémber@example.com"]`, `{"address":"mémber@example.com"}`} {
			t.Run(f.path+" JSON "+field+"이 문자열이 아닌 "+value+"면 넘긴다", func(t *testing.T) {
				if identifierRefused(f.path, jsonType, []byte(jsonWith(f.keys, value))) {
					t.Fatal("거절함")
				}
			})
		}
	}
}

func TestIdentifierRefusedKeys(t *testing.T) {
	cases := []struct {
		name, path, contentType, body string
		refused                       bool
	}{
		{"로그인 JSON 식별자 키가 대문자여도 식별자로 보고 거절한다", layout.LoginSubmitPath, jsonType, `{"IDENTIFIER":"mémber@example.com"}`, true},
		{"로그인 JSON 식별자 키의 s를 ſ로 써도 식별자로 보고 거절한다", layout.LoginSubmitPath, jsonType, `{"paſsword_identifier":"mémber@example.com"}`, true},
		{"로그인 JSON 식별자 키의 ss를 ß로 써도 식별자로 보고 거절한다", layout.LoginSubmitPath, jsonType, `{"paßword_identifier":"mémber@example.com"}`, true},
		{"로그인 JSON 식별자 키의 fi를 합자 ﬁ로 써도 식별자로 보고 거절한다", layout.LoginSubmitPath, jsonType, `{"identiﬁer":"mémber@example.com"}`, true},
		{"로그인 폼 식별자 키가 대문자여도 식별자로 보고 거절한다", layout.LoginSubmitPath, formType, "Identifier=m%C3%A9mber", true},
		{"로그인 폼 식별자 키의 s를 ſ로 쓰면 식별자로 보지 않는다", layout.LoginSubmitPath, formType, "pa%C5%BFsword_identifier=m%C3%A9mber", false},
		{"가입 JSON traits·email 키가 대문자여도 식별자로 보고 거절한다", layout.RegistrationSubmitPath, jsonType, `{"Traits":{"EMAIL":"mémber@example.com"}}`, true},
		{"가입 폼 traits.email 키가 대문자여도 식별자로 보고 거절한다", layout.RegistrationSubmitPath, formType, "TRAITS.Email=m%C3%A9mber", true},
		{"로그인 식별자가 identifier와 password_identifier 둘이면 거절하지 않는다", layout.LoginSubmitPath, jsonType, `{"identifier":"mémber@example.com","password_identifier":"mémber@example.com"}`, false},
		{"로그인 폼 식별자가 identifier와 password_identifier 둘이면 거절하지 않는다", layout.LoginSubmitPath, formType, "identifier=m%C3%A9mber&password_identifier=m%C3%A9mber", false},
		{"가입 폼 traits.email이 두 번 오면 거절하지 않는다", layout.RegistrationSubmitPath, formType, "traits.email=m%C3%A9mber&traits.email=m%C3%A9mber", false},
		{"가입 JSON 최상위 email은 식별자가 아니다", layout.RegistrationSubmitPath, jsonType, `{"email":"mémber@example.com"}`, false},
		{"가입 JSON traits가 없으면 거절하지 않는다", layout.RegistrationSubmitPath, jsonType, `{"method":"password"}`, false},
		{"로그인 JSON email은 식별자가 아니다", layout.LoginSubmitPath, jsonType, `{"email":"mémber@example.com"}`, false},
		{"설정 제출의 식별자 모양 값은 보지 않는다", layout.SettingsSubmitPath, jsonType, `{"traits":{"email":"mémber@example.com"}}`, false},
		{"검사하지 않는 경로는 보지 않는다", "/self-service/login/api", jsonType, `{"identifier":"mémber@example.com"}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := identifierRefused(c.path, c.contentType, []byte(c.body)); got != c.refused {
				t.Fatalf("identifierRefused = %v", got)
			}
		})
	}
}

func assertInvalidIdentifier(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != 400 || string(immediate.GetBody()) != invalidIdentifierJSON {
		t.Fatalf("응답이 다름: %v", resp)
	}
}

// submitBody는 요청 헤더를 보내 본문을 모아 받게 한 뒤 본문을 보내고 그 답을 돌려준다.
func submitBody(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, contentType, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	resp := exchange(t, stream, requestHeaders(method, path, contentType, false))
	if resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED {
		t.Fatalf("본문을 모아 받지 않음: %v", resp)
	}
	return exchange(t, stream, requestBody(body))
}

func TestProcessBodyRules(t *testing.T) {
	submits := []string{"/identity/self-service/login?flow=a", "/identity/self-service/registration?flow=a", "/identity/self-service/settings?flow=a",
		"/identity/self-service/verification?flow=a", "/identity/self-service/recovery?flow=a"}
	for _, path := range submits {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			t.Run(method+" "+path+"에 최상위 키에 점이 있는 JSON 본문을 보내면 400 invalid_request_body로 답한다", func(t *testing.T) {
				assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), method, path, jsonType, `{"method":"password","traits.email":"a@example.com"}`))
			})
		}
		if !strings.Contains(path, "settings") { // 설정 제출은 세션도 본다(TestProcessSettings)
			t.Run("POST "+path+"에 읽을 수 있는 본문을 보내면 본문을 바꾸지 않고 넘긴다", func(t *testing.T) {
				resp := submitBody(t, open(t, &fakeCourier{}), "POST", path, jsonType, `{"method":"password","traits":{"email":"a@example.com"}}`)
				if resp.GetRequestBody() == nil || resp.GetRequestBody().GetResponse().GetBodyMutation() != nil {
					t.Fatalf("응답이 다름: %v", resp)
				}
			})
		}
		t.Run("GET "+path+"는 본문을 받지 않고 넘긴다", func(t *testing.T) {
			resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("GET", path, "text/plain", false))
			if resp.GetRequestHeaders() == nil || resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_NONE {
				t.Fatalf("응답이 다름: %v", resp)
			}
		})
	}
	spellings := []string{"/identity/self-service/Registration/?flow=a", "/identity/self-service/LOGIN", "/identity/Self-Service/Settings//"}
	for _, path := range spellings {
		t.Run("대소문자와 끝 슬래시가 다른 "+path+"도 같은 제출로 보고 multipart 본문을 400으로 답한다", func(t *testing.T) {
			assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, multipartType, "--b0--\r\n"))
		})
	}
	for _, path := range []string{"/identity/self-service/logout/api", "/identity/self-service/login/api", "/identity/self-service/methods/oidc/callback/google", "/identity/unknown"} {
		t.Run("검사하지 않는 경로 "+path+"의 POST는 본문을 받지 않고 넘긴다", func(t *testing.T) {
			resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", path, "text/plain", false))
			if resp.GetRequestHeaders() == nil || resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_NONE {
				t.Fatalf("응답이 다름: %v", resp)
			}
		})
	}
	t.Run("본문 없는 JSON 설정 제출은 빈 본문으로 보고 요청 헤더에서 400 invalid_request_body로 답한다", func(t *testing.T) {
		assertUnreadableBody(t, exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", "/identity/self-service/settings?flow=a", jsonType, true)))
	})
	t.Run("ASCII 밖의 식별자가 있는 복구 제출은 400 invalid_identifier로 답한다", func(t *testing.T) {
		assertInvalidIdentifier(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/recovery?flow=a", formType, "method=code&email=m%C3%A9mber%40example.com"))
	})
	t.Run("GET 로그인 제출의 쿼리 문자열 식별자는 식별자 규칙이 아니라 쿼리 문자열 규칙으로 답한다", func(t *testing.T) {
		assertUnreadableBody(t, exchange(t, open(t, &fakeCourier{}), requestHeaders("GET", "/identity/self-service/login?flow=a&identifier=m%C3%A9mber", "", true)))
	})
	t.Run("인증 GET의 code에 ASCII 밖의 문자가 있어도 넘긴다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("GET", "/identity/self-service/verification?flow=a&code=%C3%A9", "", true))
		if resp.GetRequestHeaders() == nil {
			t.Fatalf("거절함: %v", resp)
		}
	})
}

func TestProcessRuleOrder(t *testing.T) {
	t.Run("본문의 표현과 식별자 규칙에 함께 걸리는 로그인 제출은 400 invalid_request_body로 답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/login?flow=a", jsonType,
			`{"method":"password","identifier":"mémber@example.com","traits.email":"member@example.com"}`))
	})
	t.Run("식별자와 쿼리 문자열 규칙에 함께 걸리는 복구 제출은 400 invalid_identifier로 답한다", func(t *testing.T) {
		assertInvalidIdentifier(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/recovery?flow=a&x=1", jsonType,
			`{"method":"code","email":"mémber@example.com"}`))
	})
	t.Run("본문의 표현과 쿼리 문자열 규칙에 함께 걸리는 설정 제출은 400 invalid_request_body로 답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/settings?flow=a&method=x", "text/plain", `{}`))
	})
	t.Run("한도를 넘은 제출은 식별자 규칙에도 걸려도 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		s := stream()
		exchange(t, s, fromIP("POST", "/identity/self-service/recovery?flow=a", jsonType, "203.0.113.1", false))
		assertRateLimited(t, exchange(t, s, requestBody(`{"method":"code","email":"mémber@example.com"}`)))
	})
	t.Run("ASCII 밖의 식별자가 있는 소셜 가입 제출은 traits.email을 빼기 전에 400 invalid_identifier로 답한다", func(t *testing.T) {
		assertInvalidIdentifier(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/registration?flow=a", jsonType,
			`{"method":"oidc","provider":"example","traits":{"email":"mémber@example.com"}}`))
	})
}
