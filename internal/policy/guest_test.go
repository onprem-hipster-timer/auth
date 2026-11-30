package policy

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

// jsonString은 s를 JSON 문자열로 쓴 것이다.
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

// newGuestStreams는 sv를 siteverify로 쓰고 게스트 규칙을 켠 Server를 띄운다.
func newGuestStreams(t *testing.T, sv *siteverify, limiter *SubmitLimiter) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	return streams(t, &Server{Courier: &fakeCourier{}, Limiter: limiter, Guest: &Guest{SchemaID: "guest", Turnstile: newTurnstile(t, sv, testSecret)}})
}

// submitWith는 extra 헤더(이름, 값 쌍)를 붙여 203.0.113.1에서 loginPath로 JSON 본문 POST 제출 하나를 보내고 그 답을 돌려준다.
func submitWith(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, body string, extra ...string) *extprocv3.ProcessingResponse {
	t.Helper()
	pairs := append([]string{":method", "POST", ":path", loginPath, "content-type", jsonType, "x-forwarded-for", "203.0.113.1"}, extra...)
	resp := exchange(t, stream, &extprocv3.ProcessingRequest{
		Request:    &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(pairs...)}},
		Attributes: sourceAddress("127.0.0.1:40000"),
	})
	if resp.GetRequestHeaders() == nil {
		return resp
	}
	return exchange(t, stream, requestBody(body))
}

func assertGuestVerificationFailed(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, guestVerifyFailed)
}

func TestGuestSchemaHandlePattern(t *testing.T) {
	data, err := os.ReadFile("../../deploy/kratos/guest.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Traits struct {
				Properties struct {
					Handle struct {
						Pattern string `json:"pattern"`
					} `json:"handle"`
				} `json:"properties"`
			} `json:"traits"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	pattern := schema.Properties.Traits.Properties.Handle.Pattern
	t.Run("guest.schema.json의 traits.handle pattern은 guestHandleDomain 주소만 허용한다", func(t *testing.T) {
		if want := `^[^@\s]+@` + regexp.QuoteMeta(guestHandleDomain) + `$`; pattern != want {
			t.Fatalf("pattern %q, guestHandleDomain으로 만든 값 %q", pattern, want)
		}
		re := regexp.MustCompile(pattern)
		if !re.MatchString("a1@"+guestHandleDomain) || re.MatchString("a1@example.com") || re.MatchString("a1@x"+guestHandleDomain) ||
			re.MatchString("a1@"+guestHandleDomain+".example.com") {
			t.Fatalf("pattern %q", pattern)
		}
	})
}

func TestProcessGuestAddressRuleOrder(t *testing.T) {
	t.Run("본문의 표현 규칙에서도 거부되는 게스트 주소 복구 제출은 400 invalid_request_body로 응답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "/identity/self-service/recovery?flow=a", jsonType,
			`{"method":"code","email":"x@guest.invalid","traits.email":"x"}`))
	})
	t.Run("email이 중복된 복구 제출은 400 invalid_request_body로 응답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "/identity/self-service/recovery?flow=a", formType,
			"email=m%40example.com&Email=x%40guest.invalid"))
	})
	t.Run("ASCII가 아닌 문자가 있는 게스트 도메인 주소는 400 invalid_identifier로 응답한다", func(t *testing.T) {
		assertInvalidIdentifier(t, submitBody(t, open(t, &fakeCourier{}), "/identity/self-service/recovery?flow=a", jsonType,
			`{"method":"code","email":"x@guest.ınvalid"}`))
	})
	t.Run("쿼리 문자열 규칙에서도 거부되는 게스트 주소 인증 제출은 400 invalid_request_body로 응답한다", func(t *testing.T) {
		assertUnreadableBody(t, submitBody(t, open(t, &fakeCourier{}), "/identity/self-service/verification?flow=a&x=1", jsonType,
			`{"method":"code","email":"x@guest.invalid"}`))
	})
	t.Run("IP별 허용 횟수를 초과한 게스트 주소 복구 제출은 429로 응답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"x@guest.invalid"}`))
	})
	t.Run("게스트 주소로 거절한 제출도 같은 식별자로 세어 6번째는 허용 횟수 5의 429로 응답한다", func(t *testing.T) {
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
	t.Run("게스트 주소로 거절한 제출도 IP로 세어 60번 거절한 뒤 61번째는 허용 횟수 60의 429로 응답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Limiter: l})
		for i := range 60 {
			// 같은 식별자의 허용 횟수를 초과하지 않게 주소를 바꾼다
			assertAddressNotAccepted(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"x`+strconv.Itoa(i)+`@guest.invalid"}`))
		}
		assertRateLimited(t, loginFrom(t, stream, "/identity/self-service/recovery?flow=a", "203.0.113.1", `{"method":"code","email":"m@example.com"}`))
	})
}

const (
	loginPath   = "/identity/self-service/login?flow=a"
	guestHandle = "0b6f8f7e-1c2d-4e5f-8a9b-0c1d2e3f4a5b@guest.invalid"
)

func guestPassword(identifier string) string {
	return `{"method":"password","identifier":` + jsonString(identifier) + `,"password":"1234"}`
}

func TestProcessGuestLoginSiteverify(t *testing.T) {
	t.Run("siteverify가 success=false로 답하면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		sv := &siteverify{body: `{"success":false}`}
		assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, sv, nil)(), guestPassword(guestHandle), "x-turnstile-token", "t"))
	})
	for name, sv := range map[string]*siteverify{
		"500으로":              {status: 500},
		"JSON이 아닌 본문으로":      {body: "<html>"},
		"success 없는 JSON으로":  {body: `{"error-codes":[]}`},
		"문자열 success JSON으로": {body: `{"success":"true"}`},
	} {
		t.Run("siteverify가 "+name+" 답하면 503 guest_verification_unavailable로 답한다", func(t *testing.T) {
			resp := submitWith(t, newGuestStreams(t, sv, nil)(), guestPassword(guestHandle), "x-turnstile-token", "t")
			if immediate := resp.GetImmediateResponse(); immediate.GetStatus().GetCode() != 503 || string(immediate.GetBody()) != guestVerificationUnavailableJSON {
				t.Fatalf("응답: %v", resp)
			}
		})
	}
	t.Run("siteverify에 닿지 않으면 503으로 답한다", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Guest: &Guest{SchemaID: "guest", Turnstile: NewTurnstile(server.URL, testSecret)}})()
		if resp := submitWith(t, stream, guestPassword(guestHandle), "x-turnstile-token", "t"); resp.GetImmediateResponse().GetStatus().GetCode() != 503 {
			t.Fatalf("응답: %v", resp)
		}
	})
	t.Run("siteverify가 시간 상한 안에 답하지 않으면 503으로 답한다", func(t *testing.T) {
		turnstile := newTurnstile(t, &siteverify{delay: 500 * time.Millisecond}, testSecret)
		turnstile.client.Timeout = 100 * time.Millisecond
		stream := streams(t, &Server{Courier: &fakeCourier{}, Guest: &Guest{SchemaID: "guest", Turnstile: turnstile}})()
		if resp := submitWith(t, stream, guestPassword(guestHandle), "x-turnstile-token", "t"); resp.GetImmediateResponse().GetStatus().GetCode() != 503 {
			t.Fatalf("응답: %v", resp)
		}
	})
	t.Run("같은 토큰으로 다시 로그인하면 siteverify를 부르지 않고 403으로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		stream := newGuestStreams(t, sv, nil)
		assertForwarded(t, submitWith(t, stream(), guestPassword(guestHandle), "x-turnstile-token", "once"))
		assertGuestVerificationFailed(t, submitWith(t, stream(), guestPassword(guestHandle), "x-turnstile-token", "once"))
		if n := len(sv.calls()); n != 1 {
			t.Fatalf("siteverify %d번", n)
		}
	})
}

// assertNoSiteverify는 siteverify를 한 번도 부르지 않았는지 본다.
func assertNoSiteverify(t *testing.T, sv *siteverify) {
	t.Helper()
	if n := len(sv.calls()); n != 0 {
		t.Fatalf("siteverify %d번", n)
	}
}

func TestProcessGuestLoginLimit(t *testing.T) {
	t.Run("IP 한도를 넘은 게스트 handle 로그인은 siteverify를 부르지 않고 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		sv := &siteverify{}
		stream := newGuestStreams(t, sv, l)
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, submitWith(t, stream(), guestPassword(guestHandle), "x-turnstile-token", "t"))
		assertNoSiteverify(t, sv)
	})
	t.Run("Turnstile로 거절한 게스트 handle 로그인도 같은 식별자로 세어 6번째는 siteverify를 부르지 않고 한도 5의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		sv := &siteverify{body: `{"success":false}`}
		stream := newGuestStreams(t, sv, l)
		for i := range 5 {
			assertGuestVerificationFailed(t, submitWith(t, stream(), guestPassword(guestHandle), "x-turnstile-token", "t"+strconv.Itoa(i)))
		}
		resp := submitWith(t, stream(), guestPassword(strings.ToUpper(guestHandle)), "x-turnstile-token", "t5")
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || header(headerMapOf(resp), "x-ratelimit-limit") != "5" || len(sv.calls()) != 5 {
			t.Fatalf("6번째: %v, siteverify %d번", resp, len(sv.calls()))
		}
	})
	t.Run("토큰 없이 거절한 게스트 handle 로그인도 IP로 세어 61번째는 한도 60의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := newGuestStreams(t, &siteverify{}, l)
		for i := range 60 {
			// 같은 식별자의 한도에 닿지 않게 handle을 바꾼다
			assertGuestVerificationFailed(t, submitWith(t, stream(), guestPassword("g"+strconv.Itoa(i)+"@guest.invalid")))
		}
		assertRateLimited(t, submitWith(t, stream(), guestPassword(guestHandle)))
	})
	t.Run("요청 한도로 거절한 로그인의 토큰은 쓰지 않아 창이 지난 뒤 같은 토큰으로 넘긴다", func(t *testing.T) {
		l, c := newTestLimiter()
		sv := &siteverify{}
		stream := newGuestStreams(t, sv, l)
		for i := range 5 {
			assertForwarded(t, submitWith(t, stream(), guestPassword(guestHandle), "x-turnstile-token", "t"+strconv.Itoa(i)))
		}
		if resp := submitWith(t, stream(), guestPassword(guestHandle), "x-turnstile-token", "kept"); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("6번째: %v", resp)
		}
		c.t = c.t.Add(DefaultLimits.Window)
		assertForwarded(t, submitWith(t, stream(), guestPassword(guestHandle), "x-turnstile-token", "kept"))
		if n := len(sv.calls()); n != 6 {
			t.Fatalf("siteverify %d번", n)
		}
	})
}
