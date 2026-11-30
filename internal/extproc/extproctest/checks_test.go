package extproctest

import (
	"strings"
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

func TestProcessQuery(t *testing.T) {
	t.Run("쿼리 문자열에 flow 밖의 키가 있는 본문 없는 폼 로그인 제출은 method가 없어 요청 헤더에서 400 invalid_method로 답한다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		assertInvalidMethod(t, exchange(t, stream, requestHeaders("POST", "/identity/self-service/login?flow=a&identifier=b", formType, true)))
	})
	t.Run("본문 있는 로그인 제출의 쿼리 문자열에 flow 밖의 키가 있으면 본문을 받은 뒤 400 invalid_request_body로 답한다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("POST", "/identity/self-service/login?flow=a&identifier=b", jsonType, false))
		require.Equal(t, extprocconfigv3.ProcessingMode_BUFFERED, resp.GetModeOverride().GetRequestBodyMode(), "본문을 모아 받지 않음: %v", resp)
		assertUnreadableBody(t, exchange(t, stream, requestBody(`{"method":"password"}`)))
	})
	t.Run("로그인 GET에 flow만 있으면 본문도 응답도 보지 않고 넘긴다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("GET", "/identity/self-service/login?flow=a", "", true))
		require.NotNil(t, resp.GetRequestHeaders(), "넘기지 않음: %v", resp)
		mode := resp.GetModeOverride()
		require.Equal(t, extprocconfigv3.ProcessingMode_NONE, mode.GetRequestBodyMode(), "처리 모드 %v", mode)
		require.Equal(t, extprocconfigv3.ProcessingMode_DEFAULT, mode.GetResponseHeaderMode(), "처리 모드 %v", mode)
	})
}

// assertHeadersOnly는 resp가 요청 헤더 단계에서 본문을 받지 않고 계속 진행하는지 검사한다.
func assertHeadersOnly(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	require.NotNil(t, resp.GetRequestHeaders(), "응답 %v", resp)
	require.Equal(t, extprocconfigv3.ProcessingMode_NONE, resp.GetModeOverride().GetRequestBodyMode(), "응답 %v", resp)
}

// canonicalBodies는 제출 경로마다 필드 이름과 키 순서가 넘기는 본문과 같은 JSON 본문이다.
var canonicalBodies = map[string]string{
	"/identity/self-service/login":        `{"identifier":"a@example.com","method":"password","password":"x"}`,
	"/identity/self-service/registration": `{"method":"password","traits":{"email":"a@example.com"}}`,
	"/identity/self-service/verification": `{"email":"a@example.com","method":"code"}`,
	"/identity/self-service/recovery":     `{"email":"a@example.com","method":"code"}`,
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
		if body, ok := canonicalBodies[strings.Split(path, "?")[0]]; ok { // 설정 제출은 세션도 본다(TestProcessSettings)
			t.Run("POST "+path+"에 필드 이름과 키 순서가 정해진 대로인 본문을 보내면 본문을 바꾸지 않고 넘긴다", func(t *testing.T) {
				resp := submitBody(t, open(t, &fakeCourier{}), "POST", path, jsonType, body)
				require.NotNil(t, resp.GetRequestBody(), "응답 %v", resp)
				require.Nil(t, resp.GetRequestBody().GetResponse().GetBodyMutation(), "응답 %v", resp)
			})
		}
		t.Run("GET "+path+"는 본문을 받지 않고 넘긴다", func(t *testing.T) {
			assertHeadersOnly(t, exchange(t, open(t, &fakeCourier{}), requestHeaders("GET", path, "text/plain", false)))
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
			assertHeadersOnly(t, exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", path, "text/plain", false)))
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
		require.NotNil(t, resp.GetRequestHeaders(), "거절함: %v", resp)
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
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: *l})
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
