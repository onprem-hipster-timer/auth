package policy

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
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

// newGuestStreams는 sv를 siteverify로 쓰고 게스트 규칙을 켠 Server를 띄운다.
func newGuestStreams(t *testing.T, sv *siteverify, limiter *SubmitLimiter) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	return streams(t, &Server{Courier: &fakeCourier{}, Limiter: limiter, Guest: &Guest{SchemaID: "guest", Turnstile: newTurnstile(t, sv, testSecret)}})
}

// submitWith는 extra 헤더(이름, 값 쌍)를 붙여 203.0.113.1에서 제출 하나를 보내고 그 답을 돌려준다.
func submitWith(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, contentType, body string, extra ...string) *extprocv3.ProcessingResponse {
	t.Helper()
	pairs := append([]string{":method", method, ":path", path, "content-type", contentType, "x-forwarded-for", "203.0.113.1"}, extra...)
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
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != 403 || string(immediate.GetBody()) != guestVerificationFailedJSON {
		t.Fatalf("403 guest_verification_failed로 답하지 않음: %v", resp)
	}
}

const (
	loginPath   = "/identity/self-service/login?flow=a"
	guestHandle = "0b6f8f7e-1c2d-4e5f-8a9b-0c1d2e3f4a5b@guest.invalid"
)

func guestPassword(identifier string) string {
	return `{"method":"password","identifier":` + jsonString(identifier) + `,"password":"1234"}`
}

func TestProcessGuestLogin(t *testing.T) {
	t.Run("게스트 handle 로그인은 X-Turnstile-Token이 통과하면 넘기고 siteverify에 그 토큰을 보낸다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "token-from-widget"))
		if calls := sv.calls(); len(calls) != 1 || calls[0].form.Get("response") != "token-from-widget" {
			t.Fatalf("siteverify 요청: %+v", calls)
		}
	})
	t.Run("X-Turnstile-Token은 Kratos로 넘기지 않는다", func(t *testing.T) {
		resp := exchange(t, newGuestStreams(t, &siteverify{}, nil)(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
			RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(":method", "POST", ":path", loginPath, "content-type", jsonType, "x-turnstile-token", "t")},
		}})
		if removed := resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders(); len(removed) != 1 || removed[0] != "x-turnstile-token" {
			t.Fatalf("지우는 헤더: %v", removed)
		}
	})
	for name, extra := range map[string][]string{
		"X-Turnstile-Token이 없는": nil,
		"X-Turnstile-Token이 빈":  {"x-turnstile-token", ""},
		"2049바이트 토큰을 보낸":        {"x-turnstile-token", strings.Repeat("a", 2049)},
	} {
		t.Run(name+" 게스트 handle 로그인은 siteverify를 부르지 않고 403 guest_verification_failed로 답한다", func(t *testing.T) {
			sv := &siteverify{}
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), extra...))
			if n := len(sv.calls()); n != 0 {
				t.Fatalf("siteverify %d번", n)
			}
		})
	}
	t.Run("2048바이트 토큰은 siteverify로 확인한다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", strings.Repeat("a", 2048)))
		if n := len(sv.calls()); n != 1 {
			t.Fatalf("siteverify %d번", n)
		}
	})
	t.Run("X-Turnstile-Token이 두 번 오면 첫 값으로 확인한다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle),
			"x-turnstile-token", "first", "x-turnstile-token", "second"))
		if calls := sv.calls(); len(calls) != 1 || calls[0].form.Get("response") != "first" {
			t.Fatalf("siteverify 요청: %+v", calls)
		}
	})
	t.Run("siteverify가 success=false로 답하면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		sv := &siteverify{body: `{"success":false}`}
		assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t"))
	})
	for name, sv := range map[string]*siteverify{
		"500으로":              {status: 500},
		"JSON이 아닌 본문으로":      {body: "<html>"},
		"success 없는 JSON으로":  {body: `{"error-codes":[]}`},
		"문자열 success JSON으로": {body: `{"success":"true"}`},
	} {
		t.Run("siteverify가 "+name+" 답하면 503 guest_verification_unavailable로 답한다", func(t *testing.T) {
			resp := submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t")
			if immediate := resp.GetImmediateResponse(); immediate.GetStatus().GetCode() != 503 || string(immediate.GetBody()) != guestVerificationUnavailableJSON {
				t.Fatalf("응답: %v", resp)
			}
		})
	}
	t.Run("siteverify에 닿지 않으면 503으로 답한다", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Guest: &Guest{SchemaID: "guest", Turnstile: NewTurnstile(server.URL, testSecret)}})()
		if resp := submitWith(t, stream, "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t"); resp.GetImmediateResponse().GetStatus().GetCode() != 503 {
			t.Fatalf("응답: %v", resp)
		}
	})
	t.Run("siteverify가 시간 상한 안에 답하지 않으면 503으로 답한다", func(t *testing.T) {
		turnstile := newTurnstile(t, &siteverify{delay: 500 * time.Millisecond}, testSecret)
		turnstile.client.Timeout = 100 * time.Millisecond
		stream := streams(t, &Server{Courier: &fakeCourier{}, Guest: &Guest{SchemaID: "guest", Turnstile: turnstile}})()
		if resp := submitWith(t, stream, "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t"); resp.GetImmediateResponse().GetStatus().GetCode() != 503 {
			t.Fatalf("응답: %v", resp)
		}
	})
	t.Run("같은 토큰으로 다시 로그인하면 siteverify를 부르지 않고 403으로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		stream := newGuestStreams(t, sv, nil)
		assertForwarded(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "once"))
		assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "once"))
		if n := len(sv.calls()); n != 1 {
			t.Fatalf("siteverify %d번", n)
		}
	})

	handleSpellings := []string{
		strings.ToUpper(guestHandle),
		strings.Replace(guestHandle, "guest.invalid", "Guest.INVALID", 1),
		"  " + guestHandle + "  ",
		"\t" + strings.ToUpper(guestHandle) + "\n",
		"\v\f\r " + guestHandle + " \r\f\v",
	}
	for _, h := range handleSpellings {
		t.Run("표기가 다른 게스트 handle "+jsonString(h)+"도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", loginPath, jsonType, guestPassword(h)))
		})
	}
	for _, h := range []string{
		strings.Replace(guestHandle, "guest.invalid", "ｇｕｅｓｔ．ｉｎｖａｌｉｄ", 1),
		strings.Replace(guestHandle, "@", "＠", 1),
		strings.Replace(guestHandle, "invalid", "İnvalid", 1),
		" " + guestHandle + "　",
	} {
		t.Run("ASCII 밖의 문자로 쓴 게스트 handle "+jsonString(h)+"은 siteverify를 부르지 않고 400 invalid_identifier로 답한다", func(t *testing.T) {
			sv := &siteverify{}
			assertInvalidIdentifier(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(h), "x-turnstile-token", "t"))
			if n := len(sv.calls()); n != 0 {
				t.Fatalf("siteverify %d번", n)
			}
		})
	}
	for _, key := range []string{"Identifier", "password_identifier", "PASSWORD_IDENTIFIER", "paſſword_identifier"} {
		t.Run("JSON 키 "+key+"에 둔 게스트 handle도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", loginPath, jsonType,
				`{"method":"password","`+key+`":"`+guestHandle+`","password":"1234"}`))
		})
	}
	for _, key := range []string{"identifier", "Password_Identifier"} {
		t.Run("폼 필드 "+key+"에 둔 게스트 handle도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", loginPath, formType,
				"method=password&"+key+"="+url.QueryEscape(guestHandle)+"&password=1234"))
		})
	}
	for _, body := range []string{
		`{"method":"code","identifier":"` + guestHandle + `"}`,
		`{"method":"oidc","identifier":"` + guestHandle + `"}`,
		`{"identifier":"` + guestHandle + `"}`,
	} {
		t.Run("method가 비밀번호가 아니어도 게스트 handle 로그인 "+body+"은 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", loginPath, jsonType, body))
		})
	}
	for _, path := range []string{"/identity/self-service/login/?flow=a", "/identity/Self-Service/Login", "/identity/self-service/LOGIN"} {
		t.Run("표기가 다른 로그인 경로 "+path+"의 게스트 handle 로그인도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), "POST", path, jsonType, guestPassword(guestHandle)))
		})
	}
	for _, method := range []string{"PUT", "PATCH", "DELETE"} {
		t.Run(method+" 게스트 handle 로그인도 토큰 없이 보내면 403으로 답한다", func(t *testing.T) {
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, &siteverify{}, nil)(), method, loginPath, jsonType, guestPassword(guestHandle)))
		})
	}
	for _, body := range []string{
		guestPassword("member@example.com"),
		guestPassword("x@guest.invalid.example.com"),
		guestPassword("x@notguest.invalid"),
		guestPassword("guest.invalid"),
		guestPassword("x@guest.invalid."),
		`{"method":"password","password":"1234"}`,
		`{"method":"password","identifier":3,"password":"1234"}`,
		`{"method":"password","identifier":null,"password":"1234"}`,
		`{"method":"password","identifier":["` + guestHandle + `"],"password":"1234"}`,
	} {
		t.Run("게스트 handle이 아닌 로그인 "+body+"은 토큰 없이 넘기고 siteverify를 부르지 않는다", func(t *testing.T) {
			sv := &siteverify{}
			assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, body))
			if n := len(sv.calls()); n != 0 {
				t.Fatalf("siteverify %d번", n)
			}
		})
	}
	t.Run("본문 없는 폼 로그인은 식별자가 없어 토큰 없이 넘긴다", func(t *testing.T) {
		resp := exchange(t, newGuestStreams(t, &siteverify{}, nil)(), requestHeaders("POST", loginPath, formType, true))
		if resp.GetRequestHeaders() == nil {
			t.Fatalf("거절함: %v", resp)
		}
	})
	doubled := []struct{ contentType, body string }{
		{jsonType, `{"identifier":"a@example.com","password_identifier":"` + guestHandle + `"}`},
		{jsonType, `{"identifier":"a@example.com","pa` + "ſſ" + `word_identifier":"` + guestHandle + `"}`},
		{formType, "identifier=a%40example.com&password_identifier=" + url.QueryEscape(guestHandle)},
	}
	for _, d := range doubled {
		t.Run("식별자가 둘인 로그인 "+d.body+"은 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
			sv := &siteverify{}
			assertUnreadableBody(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, d.contentType, d.body, "x-turnstile-token", "t"))
			if n := len(sv.calls()); n != 0 {
				t.Fatalf("siteverify %d번", n)
			}
		})
		t.Run("게스트 규칙이 꺼져 있으면 식별자가 둘인 로그인 "+d.body+"도 넘긴다", func(t *testing.T) {
			assertForwarded(t, submitWith(t, open(t, &fakeCourier{}), "POST", loginPath, d.contentType, d.body))
		})
	}
	t.Run("게스트 규칙이 꺼져 있으면 게스트 handle 로그인도 토큰 없이 넘긴다", func(t *testing.T) {
		assertForwarded(t, submitWith(t, open(t, &fakeCourier{}), "POST", loginPath, jsonType, guestPassword(guestHandle)))
	})
	t.Run("게스트 규칙을 켜도 게스트 주소의 복구 제출은 Turnstile 없이 400 address_not_accepted로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		assertAddressNotAccepted(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", "/identity/self-service/recovery?flow=a", jsonType,
			`{"method":"code","email":"x@guest.invalid"}`, "x-turnstile-token", "t"))
		if n := len(sv.calls()); n != 0 {
			t.Fatalf("siteverify %d번", n)
		}
	})
	t.Run("게스트 규칙을 켜도 가입 제출의 게스트 주소는 Turnstile 없이 넘긴다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", "/identity/self-service/registration?flow=a", jsonType,
			`{"method":"password","traits":{"email":"`+guestHandle+`"},"password":"x"}`))
		if n := len(sv.calls()); n != 0 {
			t.Fatalf("siteverify %d번", n)
		}
	})
}

func TestProcessGuestLoginRuleOrder(t *testing.T) {
	noVerification := func(t *testing.T, sv *siteverify) {
		t.Helper()
		if n := len(sv.calls()); n != 0 {
			t.Fatalf("siteverify %d번", n)
		}
	}
	t.Run("본문의 표현 규칙에도 걸리는 게스트 handle 로그인은 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		for _, b := range []struct{ contentType, body string }{
			{jsonType, `{"method":"password","identifier":"` + guestHandle + `","traits.email":"a@example.com"}`},
			{jsonType, `{"method":"password","identifier":"` + guestHandle + `","traits":"{}"}`},
			{formType, "method=password&identifier=" + url.QueryEscape(guestHandle) + "&traits=%7B%7D"},
			{"text/plain", guestPassword(guestHandle)},
			{multipartType, "--b0--\r\n"},
		} {
			sv := &siteverify{}
			assertUnreadableBody(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, b.contentType, b.body, "x-turnstile-token", "t"))
			noVerification(t, sv)
		}
	})
	t.Run("쿼리 문자열에 게스트 handle을 둔 로그인은 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		assertUnreadableBody(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath+"&identifier="+url.QueryEscape(guestHandle), jsonType,
			`{"method":"password","password":"1234"}`, "x-turnstile-token", "t"))
		noVerification(t, sv)
	})
	t.Run("값을 쿼리 문자열에 둔 로그인 GET은 토큰이 있어도 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		resp := exchange(t, newGuestStreams(t, sv, nil)(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", "GET", ":path", loginPath+"&method=password&identifier="+url.QueryEscape(guestHandle)+"&password=1234", "x-turnstile-token", "t"),
			EndOfStream: true,
		}}})
		assertUnreadableBody(t, resp)
		noVerification(t, sv)
	})
	t.Run("IP 한도를 넘은 게스트 handle 로그인은 siteverify를 부르지 않고 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		sv := &siteverify{}
		stream := newGuestStreams(t, sv, l)
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t"))
		noVerification(t, sv)
	})
	t.Run("Turnstile로 거절한 게스트 handle 로그인도 같은 식별자로 세어 6번째는 siteverify를 부르지 않고 한도 5의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		sv := &siteverify{body: `{"success":false}`}
		stream := newGuestStreams(t, sv, l)
		for i := range 5 {
			assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t"+strconv.Itoa(i)))
		}
		resp := submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(strings.ToUpper(guestHandle)), "x-turnstile-token", "t5")
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || header(headerMapOf(resp), "x-ratelimit-limit") != "5" || len(sv.calls()) != 5 {
			t.Fatalf("6번째: %v, siteverify %d번", resp, len(sv.calls()))
		}
	})
	t.Run("토큰 없이 거절한 게스트 handle 로그인도 IP로 세어 61번째는 한도 60의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := newGuestStreams(t, &siteverify{}, l)
		for i := range 60 {
			// 같은 식별자의 한도에 닿지 않게 handle을 바꾼다
			assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword("g"+strconv.Itoa(i)+"@guest.invalid")))
		}
		assertRateLimited(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle)))
	})
	t.Run("요청 한도로 거절한 로그인의 토큰은 쓰지 않아 창이 지난 뒤 같은 토큰으로 넘긴다", func(t *testing.T) {
		l, c := newTestLimiter()
		sv := &siteverify{}
		stream := newGuestStreams(t, sv, l)
		for i := range 5 {
			assertForwarded(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t"+strconv.Itoa(i)))
		}
		if resp := submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "kept"); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("6번째: %v", resp)
		}
		c.t = c.t.Add(SubmitWindow)
		assertForwarded(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "kept"))
		if n := len(sv.calls()); n != 6 {
			t.Fatalf("siteverify %d번", n)
		}
	})
}

const (
	guestSession         = `{"identity":{"id":"guest-identity","schema_id":"guest","traits":{"handle":"h","name":"민수"}},"authentication_methods":[{"method":"password"}]}`
	guestRecoverySession = `{"identity":{"id":"guest-identity","schema_id":"guest"},"authentication_methods":[{"method":"code_recovery"}]}`
	memberSession        = `{"identity":{"id":"member-identity","schema_id":"default"},"authentication_methods":[{"method":"password"}]}`
	memberRecovery       = `{"identity":{"id":"member-identity","schema_id":"default"},"authentication_methods":[{"method":"code_recovery"}]}`
	guestRename          = `{"method":"profile","traits":{"handle":"h","name":"철수"}}`
)

// newGuestSettingsStreams는 kratos를 whoami로, sv를 siteverify로 쓰고 schemaID로 게스트 규칙을 켠 Server를 띄운다.
// schemaID가 비면 게스트 규칙을 끈다.
func newGuestSettingsStreams(t *testing.T, kratos *whoami, sv *siteverify, limiter *SubmitLimiter, schemaID string) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	httpServer := httptest.NewServer(kratos)
	t.Cleanup(httpServer.Close)
	server := &Server{Courier: &fakeCourier{}, Limiter: limiter, Sessions: NewSessionLookup(httpServer.URL)}
	if schemaID != "" {
		server.Guest = &Guest{SchemaID: schemaID, Turnstile: newTurnstile(t, sv, testSecret)}
	}
	return streams(t, server)
}

func TestProcessGuestSettings(t *testing.T) {
	rename := func(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, contentType, body string, extra ...string) *extprocv3.ProcessingResponse {
		t.Helper()
		return submitWith(t, stream(), "POST", settingsPath, contentType, body, append([]string{"x-session-token", "st"}, extra...)...)
	}
	t.Run("게스트 세션의 profile 제출은 whoami를 물은 뒤 X-Turnstile-Token이 통과하면 넘긴다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertForwarded(t, rename(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
		if len(kratos.calls()) != 1 || len(sv.calls()) != 1 {
			t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
		}
	})
	t.Run("게스트 세션의 폼 profile 제출도 토큰 없이 보내면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		assertGuestVerificationFailed(t, rename(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), formType, "method=profile&traits.handle=h&traits.name=%EC%B2%A0%EC%88%98"))
	})
	t.Run("게스트 세션의 profile 제출을 토큰 없이 보내면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertGuestVerificationFailed(t, rename(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename))
		if len(sv.calls()) != 0 {
			t.Fatalf("siteverify %d번", len(sv.calls()))
		}
	})
	t.Run("siteverify가 답하지 못하면 게스트 세션의 profile 제출은 503으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		resp := rename(t, newGuestSettingsStreams(t, kratos, &siteverify{status: 500}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t")
		if resp.GetImmediateResponse().GetStatus().GetCode() != 503 || string(resp.GetImmediateResponse().GetBody()) != guestVerificationUnavailableJSON {
			t.Fatalf("응답: %v", resp)
		}
	})
	forbidden := []struct{ name, session string }{
		{"identity id가 없는 게스트 세션", `{"identity":{"schema_id":"guest"},"authentication_methods":[{"method":"password"}]}`},
		{"identity id가 빈 게스트 세션", `{"identity":{"id":"","schema_id":"guest"}}`},
		{"회원 세션", memberSession},
		{"메일 복구한 회원 세션", memberRecovery},
		{"schema_id가 Guest인 세션", `{"identity":{"id":"i","schema_id":"Guest"}}`},
		{"schema_id가 수인 세션", `{"identity":{"id":"i","schema_id":1}}`},
		{"identity가 없는 세션", `{"schema_id":"guest","id":"i"}`},
	}
	for _, f := range forbidden {
		t.Run(f.name+"의 profile 제출은 siteverify를 부르지 않고 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos, sv := &whoami{sessions: map[string]string{"st": f.session}}, &siteverify{}
			assertForbidden(t, rename(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
			if len(kratos.calls()) != 1 || len(sv.calls()) != 0 {
				t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
			}
		})
	}
	t.Run("whoami가 끝난 세션(401)으로 답하면 profile 제출은 403으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}, status: 401}
		assertForbidden(t, rename(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
	})
	t.Run("X-Session-Token이 없는 profile 제출은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"": guestSession}}
		assertForbidden(t, submitWith(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")(), "POST", settingsPath, jsonType, guestRename, "x-turnstile-token", "t"))
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
	t.Run("Kratos에 닿지 않으면 profile 제출은 502로 답한다", func(t *testing.T) {
		httpServer := httptest.NewServer(http.NotFoundHandler())
		httpServer.Close()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Sessions: NewSessionLookup(httpServer.URL), Guest: &Guest{SchemaID: "guest", Turnstile: newTurnstile(t, &siteverify{}, testSecret)}})
		if resp := rename(t, stream, jsonType, guestRename, "x-turnstile-token", "t"); resp.GetImmediateResponse().GetStatus().GetCode() != 502 {
			t.Fatalf("응답: %v", resp)
		}
	})
	t.Run("KRATOS_GUEST_SCHEMA_ID를 visitor로 두면 schema_id가 visitor인 세션만 게스트 세션으로 본다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession, "v": `{"identity":{"id":"v-identity","schema_id":"visitor"}}`}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "visitor")
		assertForbidden(t, rename(t, stream, jsonType, guestRename, "x-turnstile-token", "t1"))
		assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "v", "x-turnstile-token", "t2"))
	})
	for _, body := range []string{`{"Method":"profile","traits":{"name":"철수"}}`, `{"method":"Profile","traits":{"name":"철수"}}`, `{"method":["profile"]}`} {
		t.Run("method가 profile 하나가 아닌 게스트 세션 제출 "+body+"은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
			kratos := &whoami{sessions: map[string]string{"st": guestSession}}
			assertForbidden(t, rename(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
			if n := len(kratos.calls()); n != 0 {
				t.Fatalf("whoami %d번", n)
			}
		})
	}
	for _, body := range []string{passwordChange, `{"method":"oidc","link":"google"}`} {
		t.Run("비밀번호로 로그인한 게스트 세션의 "+body+" 제출은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos := &whoami{sessions: map[string]string{"st": guestSession}}
			assertForbidden(t, rename(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
		})
	}
	t.Run("메일 복구한 게스트 세션의 비밀번호 변경도 토큰 없이 보내면 403 guest_verification_failed로 답하고, 통과한 토큰이면 넘긴다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestRecoverySession}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")
		assertGuestVerificationFailed(t, rename(t, stream, jsonType, passwordChange))
		assertForwarded(t, rename(t, stream, jsonType, passwordChange, "x-turnstile-token", "t"))
	})
	t.Run("게스트 규칙을 켜도 메일 복구한 회원 세션의 비밀번호 변경은 siteverify를 부르지 않고 넘긴다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": memberRecovery}}, &siteverify{}
		assertForwarded(t, rename(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, passwordChange))
		if n := len(sv.calls()); n != 0 {
			t.Fatalf("siteverify %d번", n)
		}
	})
	t.Run("게스트 규칙이 꺼져 있으면 게스트 세션의 profile 제출은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		assertForbidden(t, rename(t, newGuestSettingsStreams(t, kratos, nil, nil, ""), jsonType, guestRename, "x-turnstile-token", "t"))
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
	t.Run("게스트 규칙이 꺼져 있으면 메일 복구한 게스트 세션의 비밀번호 변경은 토큰 없이 넘긴다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestRecoverySession}}
		assertForwarded(t, rename(t, newGuestSettingsStreams(t, kratos, nil, nil, ""), jsonType, passwordChange))
	})
}

func TestProcessGuestSettingsRuleOrder(t *testing.T) {
	t.Run("쿼리 문자열에 값을 둔 게스트 세션의 설정 제출은 whoami도 siteverify도 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertUnreadableBody(t, submitWith(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest")(), "POST", settingsPath+"&traits.name=x", jsonType, `{"method":"profile"}`,
			"x-session-token", "st", "x-turnstile-token", "t"))
		if len(kratos.calls()) != 0 || len(sv.calls()) != 0 {
			t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
		}
	})
	t.Run("값을 쿼리 문자열에 둔 설정 GET은 토큰이 있어도 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		resp := exchange(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest")(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", "GET", ":path", settingsPath+"&method=profile&traits.name=x", "x-session-token", "st", "x-turnstile-token", "t"),
			EndOfStream: true,
		}}})
		assertUnreadableBody(t, resp)
		if len(kratos.calls()) != 0 || len(sv.calls()) != 0 {
			t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
		}
	})
	t.Run("본문의 표현 규칙에 걸리는 게스트 세션의 profile 제출은 whoami를 묻지 않고 400으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		assertUnreadableBody(t, submitWith(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")(), "POST", settingsPath, jsonType,
			`{"method":"profile","traits.name":"x"}`, "x-session-token", "st", "x-turnstile-token", "t"))
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
	t.Run("같은 게스트 identity의 profile 제출은 10번까지 Turnstile을 확인하고 11번째는 siteverify를 부르지 않고 한도 10의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, l, "guest")
		for i := range 10 {
			assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t"+strconv.Itoa(i)))
		}
		resp := submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t10")
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || header(headerMapOf(resp), "x-ratelimit-limit") != "10" || len(sv.calls()) != 10 {
			t.Fatalf("11번째: %v, siteverify %d번", resp, len(sv.calls()))
		}
	})
	t.Run("Turnstile로 거절한 profile 제출도 identity로 세어 10번 거절한 뒤 11번째는 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, l, "guest")
		for range 10 {
			assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st"))
		}
		if resp := submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t"); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("11번째: %v", resp)
		}
	})
}
