package policy

import (
	"encoding/json/v2"
	"strconv"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

// jsonString은 s를 JSON 문자열로 쓴 것이다
func jsonString(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}

func assertAddressNotAccepted(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != 400 || string(immediate.GetBody()) != addressNotAcceptedJSON {
		t.Fatalf("400 address_not_accepted로 답하지 않음: %v", resp)
	}
}

func assertForwarded(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	if resp.GetRequestBody() == nil {
		t.Fatalf("넘기지 않음: %v", resp)
	}
}

var addressPaths = []string{"/identity/self-service/verification?flow=a", "/identity/self-service/recovery?flow=a"}

func TestProcessGuestAddress(t *testing.T) {
	for _, path := range addressPaths {
		for _, email := range []string{
			"x@guest.invalid", "x@GUEST.Invalid", "  x@guest.invalid  ", "X@Guest.INVALID\n", "\tx@guest.invalid\r\n", "\v\fX@GUEST.INVALID \r",
			"@guest.invalid",
		} {
			t.Run(path+"에 JSON email "+jsonString(email)+"을 보내면 400 address_not_accepted로 답한다", func(t *testing.T) {
				assertAddressNotAccepted(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, jsonType, `{"method":"code","email":`+jsonString(email)+`}`))
			})
		}
		for _, key := range []string{"Email", "EMAIL"} {
			t.Run(path+"의 JSON 키 "+key+"도 email로 읽어 400 address_not_accepted로 답한다", func(t *testing.T) {
				assertAddressNotAccepted(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, jsonType, `{"method":"code","`+key+`":"x@guest.invalid"}`))
			})
		}
		for _, key := range []string{"email", "Email"} {
			t.Run(path+"의 폼 필드 "+key+"에 앞뒤 공백이 있는 게스트 주소를 보내면 400 address_not_accepted로 답한다", func(t *testing.T) {
				assertAddressNotAccepted(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, formType, "method=code&"+key+"=+x%40Guest.Invalid+"))
			})
		}
		for _, method := range []string{"PUT", "PATCH", "DELETE"} {
			t.Run(method+" "+path+"의 게스트 주소도 400 address_not_accepted로 답한다", func(t *testing.T) {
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
			`{"method":"code","email":123}`,
			`{"method":"code","email":["x@guest.invalid"]}`,
			`{"method":"code","email":null}`,
		} {
			t.Run(path+"에 "+body+"를 보내면 넘긴다", func(t *testing.T) {
				assertForwarded(t, submitBody(t, open(t, &fakeCourier{}), "POST", path, jsonType, body))
			})
		}
		t.Run(path+"에 폼 email m@example.com을 보내면 넘기고 Kratos가 200으로 답하면 courier를 부른다", func(t *testing.T) {
			courier := &fakeCourier{}
			stream := open(t, courier)
			assertForwarded(t, submitBody(t, stream, "POST", path, formType, "method=code&email=m%40example.com"))
			exchange(t, stream, responseHeaders("200"))
			if courier.count() != 1 {
				t.Fatalf("courier 호출 %d번", courier.count())
			}
		})
	}
	t.Run("대소문자와 끝 슬래시가 다른 인증 제출 경로도 게스트 주소를 400 address_not_accepted로 답한다", func(t *testing.T) {
		assertAddressNotAccepted(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/Verification/?flow=a", jsonType, `{"method":"code","email":"x@guest.invalid"}`))
	})
	t.Run("가입 제출의 traits.email이 게스트 주소여도 이 규칙으로는 거절하지 않는다", func(t *testing.T) {
		assertForwarded(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/registration?flow=a", jsonType,
			`{"method":"password","traits":{"email":"x@guest.invalid"},"password":"x"}`))
	})
	t.Run("인증 GET의 쿼리 문자열 email은 쿼리 문자열 규칙으로 400 invalid_request_body로 답한다", func(t *testing.T) {
		assertUnreadableBody(t, exchange(t, open(t, &fakeCourier{}), requestHeaders("GET", "/identity/self-service/verification?flow=a&email=x%40guest.invalid", "", true)))
	})
}

func TestProcessGuestAddressRuleOrder(t *testing.T) {
	t.Run("본문의 표현 규칙에도 걸리는 게스트 주소 복구 제출은 400 invalid_request_body로 답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/recovery?flow=a", jsonType,
			`{"method":"code","email":"x@guest.invalid","traits.email":"x"}`))
	})
	t.Run("email이 겹친 복구 제출은 400 invalid_request_body로 답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/recovery?flow=a", formType,
			"email=m%40example.com&Email=x%40guest.invalid"))
	})
	t.Run("ASCII 밖의 문자가 든 게스트 도메인 주소는 400 invalid_identifier로 답한다", func(t *testing.T) {
		assertInvalidIdentifier(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/recovery?flow=a", jsonType,
			`{"method":"code","email":"x@guest.ınvalid"}`))
	})
	t.Run("쿼리 문자열 규칙에도 걸리는 게스트 주소 인증 제출은 400 invalid_request_body로 답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "POST", "/identity/self-service/verification?flow=a&x=1", jsonType,
			`{"method":"code","email":"x@guest.invalid"}`))
	})
	t.Run("IP 한도를 넘은 게스트 주소 복구 제출은 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"x@guest.invalid"}`))
	})
	t.Run("게스트 주소로 거절한 제출도 같은 식별자로 세어 6번째는 한도 5의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		for range 5 {
			assertAddressNotAccepted(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"x@guest.invalid"}`))
		}
		resp := loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":" X@guest.invalid"}`)
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || header(headerMapOf(resp), "x-ratelimit-limit") != "5" {
			t.Fatalf("6번째: %v", resp)
		}
	})
	t.Run("게스트 주소로 거절한 제출도 IP로 세어 60번 거절한 뒤 61번째는 한도 60의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		for i := range 60 {
			// 같은 식별자의 한도에 닿지 않게 주소를 바꾼다
			assertAddressNotAccepted(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"x`+strconv.Itoa(i)+`@guest.invalid"}`))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"m@example.com"}`))
	})
}
