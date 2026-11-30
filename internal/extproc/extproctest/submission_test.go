package extproctest

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// methodlessSubmits는 method가 없거나 문자열이 아니거나 그 경로에 정의되지 않은 제출 본문이다.
var methodlessSubmits = []struct{ name, contentType, body string }{
	{"method가 없는 JSON", jsonType, `{"password":"x"}`},
	{"method가 문자열이 아닌 JSON", jsonType, `{"method":1}`},
	{"method가 정의되지 않은 값인 JSON", jsonType, `{"method":"unknown"}`},
	{"method가 없는 폼", formType, "password=x"},
	{"method가 정의되지 않은 값인 폼", formType, "method=unknown"},
}

var submitPaths = []string{"/identity/self-service/login?flow=a", "/identity/self-service/registration?flow=a",
	"/identity/self-service/verification?flow=a", "/identity/self-service/recovery?flow=a"}

func TestProcessSubmissionMethod(t *testing.T) {
	for _, path := range submitPaths {
		for _, s := range methodlessSubmits {
			t.Run(path+"에 "+s.name+" 본문을 보내면 400 invalid_method로 답한다", func(t *testing.T) {
				assertInvalidMethod(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, s.contentType, s.body))
			})
		}
	}
	t.Run("method가 없는 로그인 제출도 IP별 요청 제한에 세어 61번째는 429로 답한다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 60 {
			assertInvalidMethod(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"a@example.com"}`))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin))
	})
	t.Run("method가 없는 로그인 제출은 식별자로 세지 않는다", func(t *testing.T) {
		stream, _ := newIdentifierLimitStreams(t)
		for range 5 {
			assertInvalidMethod(t, loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", `{"identifier":"member@example.com"}`))
		}
		require.True(t, passedBody(loginFrom(t, stream, "/identity/self-service/login", "203.0.113.1", memberLogin)), "거절함")
	})
}

func TestProcessSubmissionFields(t *testing.T) {
	undefined := []struct{ name, path, contentType, body, field string }{
		{"로그인 password에 traits가 있는 JSON", "/identity/self-service/login?flow=a", jsonType, `{"method":"password","identifier":"a@example.com","traits":{}}`, "traits"},
		{"로그인 password에 정의되지 않은 필드가 있는 폼", "/identity/self-service/login?flow=a", formType, "method=password&identifier=a&x=1", "x"},
		{"가입 password에 정의되지 않은 필드가 있는 JSON", "/identity/self-service/registration?flow=a", jsonType, `{"method":"password","x":1}`, "x"},
		{"인증 code에 password가 있는 JSON", "/identity/self-service/verification?flow=a", jsonType, `{"method":"code","password":"x"}`, "password"},
		{"복구 code에 정의되지 않은 필드가 있는 폼", "/identity/self-service/recovery?flow=a", formType, "method=code&x=1", "x"},
	}
	for _, r := range undefined {
		t.Run(r.name+" 본문을 보내면 400 undefined_field로 답한다", func(t *testing.T) {
			assertResponse(t, submitBody(t, open(t, &fakeCourier{}), "POST", r.path, r.contentType, r.body), undefinedField(r.field))
		})
	}
	wrongType := []struct{ name, path, contentType, body, field, want string }{
		{"로그인 password의 password가 수인 JSON", "/identity/self-service/login?flow=a", jsonType, `{"method":"password","password":1}`, "password", "문자열"},
		{"로그인 password의 password가 null인 JSON", "/identity/self-service/login?flow=a", jsonType, `{"method":"password","password":null}`, "password", "문자열"},
		{"가입 password의 transient_payload가 배열인 JSON", "/identity/self-service/registration?flow=a", jsonType, `{"method":"password","transient_payload":[1]}`, "transient_payload", "객체"},
		{"가입 password의 transient_payload를 점 없는 키로 보낸 폼", "/identity/self-service/registration?flow=a", formType, "method=password&transient_payload=x", "transient_payload", "객체"},
	}
	for _, r := range wrongType {
		t.Run(r.name+" 본문을 보내면 400 invalid_field_type으로 답한다", func(t *testing.T) {
			assertResponse(t, submitBody(t, open(t, &fakeCourier{}), "POST", r.path, r.contentType, r.body), invalidFieldType(r.field, r.want))
		})
	}
	forwarded := []struct{ name, path, contentType, body, want string }{
		{"필수 필드 password가 없는 로그인 JSON은 password 없이", "/identity/self-service/login?flow=a", jsonType,
			`{"method":"password","identifier":"a@example.com"}`, `{"identifier":"a@example.com","method":"password"}`},
		{"빈 password가 있는 로그인 JSON은 빈 값 그대로", "/identity/self-service/login?flow=a", jsonType,
			`{"password":"","method":"password","identifier":"a@example.com"}`, `{"identifier":"a@example.com","method":"password","password":""}`},
		{"키 순서와 대소문자가 다른 가입 폼은 정의된 이름으로 키를 정렬해", "/identity/self-service/registration?flow=a", formType,
			"Traits.email=a%40example.com&Method=password", "method=password&traits.email=a%40example.com"},
		{"transient_payload의 큰 정수가 있는 가입 JSON은 받은 표기대로", "/identity/self-service/registration?flow=a", jsonType,
			`{"transient_payload":{"n":12345678901234567890123,"z":null},"method":"password"}`, `{"method":"password","transient_payload":{"n":12345678901234567890123,"z":null}}`},
	}
	for _, f := range forwarded {
		t.Run(f.name+" 넘긴다", func(t *testing.T) {
			resp := submitBody(t, open(t, &fakeCourier{}), "POST", f.path, f.contentType, f.body)
			require.NotNil(t, resp.GetRequestBody(), "넘기지 않음: %v", resp)
			require.Equal(t, f.want, string(resp.GetRequestBody().GetResponse().GetBodyMutation().GetBody()), "응답 %v", resp)
		})
	}
}
