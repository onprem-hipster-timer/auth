package extproctest

import (
	"strconv"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

func assertAddressNotAccepted(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	require.Equal(t, 400, int(immediate.GetStatus().GetCode()), "400 address_not_accepted로 답하지 않음: %v", resp)
	require.Equal(t, `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request",`+
		`"reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`, string(immediate.GetBody()))
}

var addressPaths = []string{"/identity/self-service/verification?flow=a", "/identity/self-service/recovery?flow=a"}

func TestProcessGuestAddress(t *testing.T) {
	for _, path := range addressPaths {
		for _, email := range []string{
			"x@guest.invalid", "x@GUEST.Invalid", "  x@guest.invalid  ", "X@Guest.INVALID\n", "\tx@guest.invalid\r\n", "\v\fX@GUEST.INVALID \r",
			"@guest.invalid",
		} {
			t.Run(path+"에 JSON email "+jsonString(email)+"을 보내면 400 address_not_accepted로 응답한다", func(t *testing.T) {
				assertAddressNotAccepted(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, jsonType, `{"method":"code","email":`+jsonString(email)+`}`))
			})
		}
		for _, c := range []struct{ name, contentType, body string }{
			{"JSON 키 Email도 email로 읽어", jsonType, `{"method":"code","Email":"x@guest.invalid"}`},
			{"JSON 키 EMAIL도 email로 읽어", jsonType, `{"method":"code","EMAIL":"x@guest.invalid"}`},
			{"폼 필드 email에 앞뒤 공백이 있는 게스트 주소를 보내면", formType, "method=code&email=+x%40Guest.Invalid+"},
			{"폼 필드 Email에 앞뒤 공백이 있는 게스트 주소를 보내면", formType, "method=code&Email=+x%40Guest.Invalid+"},
		} {
			t.Run(path+"의 "+c.name+" 400 address_not_accepted로 응답한다", func(t *testing.T) {
				assertAddressNotAccepted(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, c.contentType, c.body))
			})
		}
		for _, method := range []string{"PUT", "PATCH", "DELETE"} {
			t.Run(method+" "+path+"의 게스트 주소도 400 address_not_accepted로 응답한다", func(t *testing.T) {
				assertAddressNotAccepted(t, submitBody(t, open(t, &fakeCourier{}), method, path, jsonType, `{"method":"code","email":"x@guest.invalid"}`))
			})
		}
		for _, body := range []string{
			`{"method":"code","email":"m@example.com"}`,
			`{"method":"code","code":"123456"}`,
			`{"method":"code","email":"x@guest.invalid.example.com"}`,
			`{"method":"code","email":"x@notguest.invalid"}`,
			`{"method":"code","email":"guest.invalid"}`,
			`{"method":"code","email":"x@guest.invalid."}`,
			`{"method":"code","email":"x@guest.invalid\u001f"}`,
		} {
			t.Run(path+"에 "+body+"를 보내면 전달한다", func(t *testing.T) {
				assertForwarded(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, jsonType, body))
			})
		}
		t.Run(path+"에 폼 email m@example.com을 보내면 전달하고 Kratos가 200으로 응답하면 courier를 호출한다", func(t *testing.T) {
			courier := &fakeCourier{}
			stream := open(t, courier)
			assertForwarded(t, submitBody(t, stream, "POST", path, formType, "method=code&email=m%40example.com"))
			exchange(t, stream, responseHeaders("200"))
			require.Equal(t, 1, courier.count(), "courier 호출 횟수")
		})
	}
	t.Run("대소문자와 끝 슬래시가 다른 인증 제출 경로도 게스트 주소를 400 address_not_accepted로 응답한다", func(t *testing.T) {
		assertAddressNotAccepted(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/Verification/?flow=a", jsonType, `{"method":"code","email":"x@guest.invalid"}`))
	})
	t.Run("가입 제출의 traits.email이 게스트 주소여도 이 규칙으로는 거절하지 않는다", func(t *testing.T) {
		assertForwarded(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/registration?flow=a", jsonType,
			`{"method":"password","traits":{"email":"x@guest.invalid"},"password":"x"}`))
	})
	t.Run("인증 GET의 쿼리 문자열 email은 쿼리 문자열 규칙으로 400 invalid_request_body로 응답한다", func(t *testing.T) {
		assertUnreadableBody(t, exchange(t, open(t, &fakeCourier{}), requestHeaders("GET", "/identity/self-service/verification?flow=a&email=x%40guest.invalid", "", true)))
	})
}

func TestProcessGuestAddressNotString(t *testing.T) {
	for _, path := range addressPaths {
		for _, body := range []string{
			`{"method":"code","email":123}`,
			`{"method":"code","email":["x@guest.invalid"]}`,
			`{"method":"code","email":null}`,
		} {
			t.Run(path+"에 email이 문자열이 아닌 "+body+"를 보내면 400 invalid_field_type으로 응답한다", func(t *testing.T) {
				assertResponse(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, jsonType, body), invalidFieldType("email", "문자열"))
			})
		}
	}
}

func TestProcessGuestAddressRuleOrder(t *testing.T) {
	t.Run("본문의 표현 규칙에서도 거부되는 게스트 주소 복구 제출은 400 invalid_request_body로 응답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/recovery?flow=a", jsonType,
			`{"method":"code","email":"x@guest.invalid","traits.email":"x"}`))
	})
	t.Run("email이 중복된 복구 제출은 400 invalid_request_body로 응답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/recovery?flow=a", formType,
			"email=m%40example.com&Email=x%40guest.invalid"))
	})
	t.Run("ASCII가 아닌 문자가 있는 게스트 도메인 주소는 400 invalid_identifier로 응답한다", func(t *testing.T) {
		assertInvalidIdentifier(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/recovery?flow=a", jsonType,
			`{"method":"code","email":"x@guest.ınvalid"}`))
	})
	t.Run("쿼리 문자열 규칙에서도 거부되는 게스트 주소 인증 제출은 400 invalid_request_body로 응답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/verification?flow=a&x=1", jsonType,
			`{"method":"code","email":"x@guest.invalid"}`))
	})
	t.Run("IP별 허용 횟수를 초과한 게스트 주소 복구 제출은 429로 응답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: *l})
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"x@guest.invalid"}`))
	})
	t.Run("게스트 주소로 거절한 제출도 같은 식별자로 세어 6번째는 허용 횟수 5의 429로 응답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: *l})
		for range 5 {
			assertAddressNotAccepted(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"x@guest.invalid"}`))
		}
		resp := loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":" X@guest.invalid"}`)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "6번째: %v", resp)
		require.Equal(t, "5", rateLimitLimit(resp), "6번째: %v", resp)
	})
	t.Run("게스트 주소로 거절한 제출도 IP로 세어 60번 거절한 뒤 61번째는 허용 횟수 60의 429로 응답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: *l})
		for i := range 60 {
			// 같은 식별자의 허용 횟수를 초과하지 않게 주소를 바꾼다
			assertAddressNotAccepted(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"x`+strconv.Itoa(i)+`@guest.invalid"}`))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"m@example.com"}`))
	})
}
