package extproctest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func assertAddressNotAccepted(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	require.Equal(t, 400, int(immediate.GetStatus().GetCode()), "400 address_not_accepted로 답하지 않음: %v", resp)
	require.Equal(t, `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request",`+
		`"reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`, string(immediate.GetBody()))
}

// newGuestStreams는 sv를 siteverify로 쓰고 게스트 규칙을 켠 Server를 띄운다.
func newGuestStreams(t *testing.T, sv *siteverify, limiter *policy.Rules) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	server := &extproc.Server{Courier: &fakeCourier{}}
	if limiter != nil {
		server.Rules = *limiter
	}
	server.Rules.Guest = &policy.Guest{SchemaID: "guest", Turnstile: newTurnstile(t, sv, testSecret)}
	return streams(t, server)
}

func assertGuestVerificationFailed(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, policy.Response{Status: http.StatusForbidden, Body: `{"error":{"id":"guest_verification_failed","code":403,` +
		`"status":"Forbidden","reason":"확인을 통과하지 못했습니다. 다시 시도하세요."}}`})
}

// siteverify는 Turnstile siteverify 자리의 서버다. 받은 요청을 기록하고 정한 상태와 본문으로 답한다.
type siteverify struct {
	mu       sync.Mutex
	requests []siteverifyRequest
	status   int    // 0이면 200
	body     string // 비면 {"success":true}
	delay    time.Duration
}

func (s *siteverify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	s.mu.Lock()
	s.requests = append(s.requests, siteverifyRequest{r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.PostForm})
	status, body, delay := s.status, s.body, s.delay
	s.mu.Unlock()
	time.Sleep(delay)
	if status == http.StatusFound {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
		return
	}
	if status != 0 {
		w.WriteHeader(status)
	}
	if body == "" {
		body = `{"success":true}`
	}
	_, _ = w.Write([]byte(body))
}

func (s *siteverify) calls() []siteverifyRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]siteverifyRequest(nil), s.requests...)
}

type siteverifyRequest struct {
	method, path, contentType string
	form                      url.Values
}

const testSecret = "test-secret"

// newTurnstile은 sv를 siteverify로 쓰는 Client다.
func newTurnstile(t *testing.T, sv *siteverify, secret string) *turnstile.Client {
	t.Helper()
	server := httptest.NewServer(sv)
	t.Cleanup(server.Close)
	return turnstile.New(server.URL+"/turnstile/v0/siteverify", secret)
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

const (
	loginPath   = "/identity/self-service/login?flow=a"
	guestHandle = "0b6f8f7e-1c2d-4e5f-8a9b-0c1d2e3f4a5b@guest.invalid"
)

func guestPassword(identifier string) string {
	return `{"method":"password","identifier":` + jsonString(identifier) + `,"password":"1234"}`
}

func TestProcessGuestLoginToken(t *testing.T) {
	t.Run("게스트 handle 로그인은 X-Turnstile-Token이 통과하면 넘기고 siteverify에 그 토큰을 보낸다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "token-from-widget"))
		calls := sv.calls()
		require.Len(t, calls, 1, "siteverify 요청 %+v", calls)
		require.Equal(t, "token-from-widget", calls[0].form.Get("response"))
	})
	t.Run("X-Turnstile-Token은 제거하지 않고 전달한다", func(t *testing.T) {
		resp := exchange(t, newGuestStreams(t, &siteverify{}, nil)(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
			RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(":method", "POST", ":path", loginPath, "content-type", jsonType, "x-turnstile-token", "t")},
		}})
		require.Empty(t, resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders(), "지우는 헤더")
	})
	for name, extra := range map[string][]string{
		"X-Turnstile-Token이 없는": nil,
		"X-Turnstile-Token이 빈":  {"x-turnstile-token", ""},
		"2049바이트 토큰을 보낸":        {"x-turnstile-token", strings.Repeat("a", 2049)},
	} {
		t.Run(name+" 게스트 handle 로그인은 siteverify를 부르지 않고 403 guest_verification_failed로 답한다", func(t *testing.T) {
			sv := &siteverify{}
			assertGuestVerificationFailed(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), extra...))
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
	t.Run("2048바이트 토큰은 siteverify로 확인한다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", strings.Repeat("a", 2048)))
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
	t.Run("X-Turnstile-Token이 두 번 오면 첫 값으로 확인한다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, guestPassword(guestHandle),
			"x-turnstile-token", "first", "x-turnstile-token", "second"))
		calls := sv.calls()
		require.Len(t, calls, 1, "siteverify 요청 %+v", calls)
		require.Equal(t, "first", calls[0].form.Get("response"))
	})
}

func TestProcessGuestLoginSiteverify(t *testing.T) {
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
			immediate := resp.GetImmediateResponse()
			require.Equal(t, 503, int(immediate.GetStatus().GetCode()), "응답 %v", resp)
			require.Equal(t, `{"error":{"id":"guest_verification_unavailable","code":503,`+
				`"status":"Service Unavailable","reason":"확인 서비스에 연결할 수 없습니다."}}`, string(immediate.GetBody()))
		})
	}
	t.Run("siteverify에 닿지 않으면 503으로 답한다", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Guest: &policy.Guest{SchemaID: "guest", Turnstile: turnstile.New(server.URL, testSecret)}}})()
		resp := submitWith(t, stream, "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t")
		require.Equal(t, 503, int(resp.GetImmediateResponse().GetStatus().GetCode()), "응답: %v", resp)
	})
	t.Run("같은 토큰으로 다시 로그인하면 siteverify를 부르지 않고 403으로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		stream := newGuestStreams(t, sv, nil)
		assertForwarded(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "once"))
		assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "once"))
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
}

func TestProcessGuestLoginHandle(t *testing.T) {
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
			require.Empty(t, sv.calls(), "siteverify 요청")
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
		`{"method":"identifier_first","identifier":"` + guestHandle + `"}`,
		`{"method":"webauthn","identifier":"` + guestHandle + `"}`,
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
}

func TestProcessGuestLoginNotGuest(t *testing.T) {
	for _, body := range []string{
		guestPassword("member@example.com"),
		guestPassword("x@guest.invalid.example.com"),
		guestPassword("x@notguest.invalid"),
		guestPassword("guest.invalid"),
		guestPassword("x@guest.invalid."),
		`{"method":"password","password":"1234"}`,
	} {
		t.Run("게스트 handle이 아닌 로그인 "+body+"은 토큰 없이 넘기고 siteverify를 부르지 않는다", func(t *testing.T) {
			sv := &siteverify{}
			assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, jsonType, body))
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
}

func TestProcessGuestLoginBodyRefused(t *testing.T) {
	refused := []struct {
		name string
		send func(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient) *extprocv3.ProcessingResponse
		want policy.Response
	}{
		{"식별자가 수인 로그인은 siteverify를 부르지 않고 400 invalid_field_type으로 답한다", jsonLogin(`{"method":"password","identifier":3,"password":"1234"}`), invalidFieldType("identifier", "문자열")},
		{"식별자가 null인 로그인은 siteverify를 부르지 않고 400 invalid_field_type으로 답한다", jsonLogin(`{"method":"password","identifier":null,"password":"1234"}`), invalidFieldType("identifier", "문자열")},
		{"식별자가 배열인 로그인은 siteverify를 부르지 않고 400 invalid_field_type으로 답한다", jsonLogin(`{"method":"password","identifier":["` + guestHandle + `"],"password":"1234"}`), invalidFieldType("identifier", "문자열")},
		{"본문 없는 폼 로그인은 요청 헤더 단계에서 siteverify를 부르지 않고 400 invalid_method로 답한다", func(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient) *extprocv3.ProcessingResponse {
			return exchange(t, stream, requestHeaders("POST", loginPath, formType, true))
		}, invalidMethod},
	}
	for _, r := range refused {
		t.Run(r.name, func(t *testing.T) {
			sv := &siteverify{}
			assertResponse(t, r.send(t, newGuestStreams(t, sv, nil)()), r.want)
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
}

// jsonLogin은 JSON 로그인 제출 body를 보내는 함수다.
func jsonLogin(body string) func(*testing.T, extprocv3.ExternalProcessor_ProcessClient) *extprocv3.ProcessingResponse {
	return func(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient) *extprocv3.ProcessingResponse {
		return submitWith(t, stream, "POST", loginPath, jsonType, body)
	}
}

func TestProcessGuestLoginTwoIdentifiers(t *testing.T) {
	doubled := []struct{ contentType, body string }{
		{jsonType, `{"method":"password","identifier":"a@example.com","password_identifier":"` + guestHandle + `"}`},
		{jsonType, `{"method":"password","identifier":"a@example.com","pa` + "ſſ" + `word_identifier":"` + guestHandle + `"}`},
		{formType, "method=password&identifier=a%40example.com&password_identifier=" + url.QueryEscape(guestHandle)},
	}
	for _, d := range doubled {
		t.Run("식별자가 둘인 로그인 "+d.body+"은 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
			sv := &siteverify{}
			assertUnreadableBody(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath, d.contentType, d.body, "x-turnstile-token", "t"))
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
		t.Run("게스트 규칙이 꺼져 있으면 식별자가 둘인 로그인 "+d.body+"도 넘긴다", func(t *testing.T) {
			assertForwarded(t, submitWith(t, open(t, &fakeCourier{}), "POST", loginPath, d.contentType, d.body))
		})
	}
}

func TestProcessGuestRuleScope(t *testing.T) {
	t.Run("게스트 규칙이 꺼져 있으면 게스트 handle 로그인도 토큰 없이 넘긴다", func(t *testing.T) {
		assertForwarded(t, submitWith(t, open(t, &fakeCourier{}), "POST", loginPath, jsonType, guestPassword(guestHandle)))
	})
	t.Run("게스트 규칙을 켜도 게스트 주소의 복구 제출은 Turnstile 없이 400 address_not_accepted로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		assertAddressNotAccepted(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", "/identity/self-service/recovery?flow=a", jsonType,
			`{"method":"code","email":"x@guest.invalid"}`, "x-turnstile-token", "t"))
		require.Empty(t, sv.calls(), "siteverify 요청")
	})
	t.Run("게스트 규칙을 켜도 가입 제출의 게스트 주소는 Turnstile 없이 넘긴다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", "/identity/self-service/registration?flow=a", jsonType,
			`{"method":"password","traits":{"email":"`+guestHandle+`"},"password":"x"}`))
		require.Empty(t, sv.calls(), "siteverify 요청")
	})
}

// assertNoSiteverify는 siteverify를 한 번도 부르지 않았는지 본다.
func assertNoSiteverify(t *testing.T, sv *siteverify) {
	t.Helper()
	require.Empty(t, sv.calls(), "siteverify 요청")
}

func TestProcessGuestLoginRuleOrder(t *testing.T) {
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
			assertNoSiteverify(t, sv)
		}
	})
	t.Run("쿼리 문자열에 게스트 handle을 둔 로그인은 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		assertUnreadableBody(t, submitWith(t, newGuestStreams(t, sv, nil)(), "POST", loginPath+"&identifier="+url.QueryEscape(guestHandle), jsonType,
			`{"method":"password","password":"1234"}`, "x-turnstile-token", "t"))
		assertNoSiteverify(t, sv)
	})
	t.Run("값을 쿼리 문자열에 둔 로그인 GET은 토큰이 있어도 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		resp := exchange(t, newGuestStreams(t, sv, nil)(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", "GET", ":path", loginPath+"&method=password&identifier="+url.QueryEscape(guestHandle)+"&password=1234", "x-turnstile-token", "t"),
			EndOfStream: true,
		}}})
		assertUnreadableBody(t, resp)
		assertNoSiteverify(t, sv)
	})
}

func TestProcessGuestLoginLimit(t *testing.T) {
	t.Run("IP 한도를 넘은 게스트 handle 로그인은 siteverify를 부르지 않고 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		sv := &siteverify{}
		stream := newGuestStreams(t, sv, l)
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertRateLimited(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t"))
		assertNoSiteverify(t, sv)
	})
	t.Run("Turnstile로 거절한 게스트 handle 로그인도 같은 식별자로 세어 6번째는 siteverify를 부르지 않고 한도 5의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		sv := &siteverify{body: `{"success":false}`}
		stream := newGuestStreams(t, sv, l)
		for i := range 5 {
			assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "t"+strconv.Itoa(i)))
		}
		resp := submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(strings.ToUpper(guestHandle)), "x-turnstile-token", "t5")
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "6번째: %v", resp)
		require.Equal(t, "5", rateLimitLimit(resp), "6번째: %v", resp)
		require.Len(t, sv.calls(), 5, "siteverify 요청")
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
		resp := submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "kept")
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "6번째: %v", resp)
		c.t = c.t.Add(policy.DefaultLimits.Window)
		assertForwarded(t, submitWith(t, stream(), "POST", loginPath, jsonType, guestPassword(guestHandle), "x-turnstile-token", "kept"))
		require.Len(t, sv.calls(), 6, "siteverify 요청")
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
func newGuestSettingsStreams(t *testing.T, kratos *fakeWhoami, sv *siteverify, limiter *policy.Rules, schemaID string) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	httpServer := httptest.NewServer(kratos)
	t.Cleanup(httpServer.Close)
	server := &extproc.Server{Courier: &fakeCourier{}}
	if limiter != nil {
		server.Rules = *limiter
	}
	server.Rules.Sessions = whoami.New(httpServer.URL)
	if schemaID != "" {
		server.Rules.Guest = &policy.Guest{SchemaID: schemaID, Turnstile: newTurnstile(t, sv, testSecret)}
	}
	return streams(t, server)
}

// sessionSubmit은 X-Session-Token st와 extra 헤더(이름, 값 쌍)를 붙여 설정 제출 하나를 보내고 그 답을 돌려준다.
func sessionSubmit(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, contentType, body string, extra ...string) *extprocv3.ProcessingResponse {
	t.Helper()
	return submitWith(t, stream(), "POST", settingsPath, contentType, body, append([]string{"x-session-token", "st"}, extra...)...)
}

func assertHandleImmutable(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, policy.Response{Status: http.StatusForbidden, Body: `{"error":{"id":"guest_handle_immutable","code":403,` +
		`"status":"Forbidden","reason":"게스트 계정의 handle은 변경할 수 없습니다."}}`})
}

func TestProcessGuestSettingsTurnstile(t *testing.T) {
	t.Run("게스트 세션의 profile 제출은 whoami를 물은 뒤 X-Turnstile-Token이 통과하면 넘긴다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
		require.Len(t, kratos.calls(), 1, "whoami 요청")
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
	t.Run("Cookie의 게스트 세션도 profile 제출을 토큰 없이 보내면 403 guest_verification_failed로 답하고, 토큰이 통과하면 넘긴다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"ory_kratos_session=g": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, nil, "guest")
		assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "cookie", "ory_kratos_session=g"))
		assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "cookie", "ory_kratos_session=g", "x-turnstile-token", "t"))
		require.Len(t, kratos.calls(), 2, "whoami 요청")
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
	t.Run("게스트 세션의 폼 profile 제출도 토큰 없이 보내면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		assertGuestVerificationFailed(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), formType, "method=profile&traits.handle=h&traits.name=%EC%B2%A0%EC%88%98"))
	})
	t.Run("게스트 세션의 profile 제출을 토큰 없이 보내면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertGuestVerificationFailed(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename))
		require.Empty(t, sv.calls(), "siteverify 요청")
	})
	t.Run("siteverify가 답하지 못하면 게스트 세션의 profile 제출은 503으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		resp := sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{status: 500}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t")
		require.Equal(t, 503, int(resp.GetImmediateResponse().GetStatus().GetCode()), "응답 %v", resp)
		require.Equal(t, `{"error":{"id":"guest_verification_unavailable","code":503,`+
			`"status":"Service Unavailable","reason":"확인 서비스에 연결할 수 없습니다."}}`, string(resp.GetImmediateResponse().GetBody()))
	})
}

func TestProcessGuestSettingsSession(t *testing.T) {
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
			kratos, sv := &fakeWhoami{sessions: map[string]string{"st": f.session}}, &siteverify{}
			assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
			require.Len(t, kratos.calls(), 1, "whoami 요청")
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
	t.Run("whoami가 끝난 세션(401)으로 답하면 profile 제출은 403으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}, status: 401}
		assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
	})
	t.Run("X-Session-Token이 없는 profile 제출은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"": guestSession}}
		assertForbidden(t, submitWith(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")(), "POST", settingsPath, jsonType, guestRename, "x-turnstile-token", "t"))
		require.Empty(t, kratos.calls(), "whoami 요청")
	})
	t.Run("Kratos에 닿지 않으면 profile 제출은 502로 답한다", func(t *testing.T) {
		httpServer := httptest.NewServer(http.NotFoundHandler())
		httpServer.Close()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Sessions: whoami.New(httpServer.URL), Guest: &policy.Guest{SchemaID: "guest", Turnstile: newTurnstile(t, &siteverify{}, testSecret)}}})
		resp := sessionSubmit(t, stream, jsonType, guestRename, "x-turnstile-token", "t")
		require.Equal(t, 502, int(resp.GetImmediateResponse().GetStatus().GetCode()), "응답: %v", resp)
	})
	t.Run("KRATOS_GUEST_SCHEMA_ID를 visitor로 두면 schema_id가 visitor인 세션만 게스트 세션으로 본다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession, "v": `{"identity":{"id":"v-identity","schema_id":"visitor","traits":{"handle":"h"}}}`}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "visitor")
		assertForbidden(t, sessionSubmit(t, stream, jsonType, guestRename, "x-turnstile-token", "t1"))
		assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "v", "x-turnstile-token", "t2"))
	})
}

func TestProcessGuestSettingsMethod(t *testing.T) {
	t.Run("게스트 세션의 Method 키 profile 제출은 profile 제출로 보고 handle이 없어 whoami를 물은 뒤 403 guest_handle_immutable로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		assertHandleImmutable(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, `{"Method":"profile","traits":{"name":"철수"}}`, "x-turnstile-token", "t"))
		require.Len(t, kratos.calls(), 1, "whoami 요청")
	})
	for _, body := range []string{`{"method":"Profile","traits":{"name":"철수"}}`, `{"method":["profile"]}`} {
		t.Run("method가 profile 하나가 아닌 게스트 세션 제출 "+body+"은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
			assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
			require.Empty(t, kratos.calls(), "whoami 요청")
		})
	}
	for _, body := range []string{passwordChange, `{"method":"oidc","link":"example"}`} {
		t.Run("비밀번호로 로그인한 게스트 세션의 "+body+" 제출은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
			assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
		})
	}
	t.Run("메일 복구한 게스트 세션의 비밀번호 변경도 토큰 없이 보내면 403 guest_verification_failed로 답하고, 통과한 토큰이면 넘긴다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestRecoverySession}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")
		assertGuestVerificationFailed(t, sessionSubmit(t, stream, jsonType, passwordChange))
		assertForwarded(t, sessionSubmit(t, stream, jsonType, passwordChange, "x-turnstile-token", "t"))
	})
	t.Run("게스트 규칙을 켜도 메일 복구한 회원 세션의 비밀번호 변경은 siteverify를 부르지 않고 넘긴다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": memberRecovery}}, &siteverify{}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, passwordChange))
		assertNoSiteverify(t, sv)
	})
	t.Run("게스트 규칙이 꺼져 있으면 게스트 세션의 profile 제출은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, nil, nil, ""), jsonType, guestRename, "x-turnstile-token", "t"))
		require.Empty(t, kratos.calls(), "whoami 요청")
	})
	t.Run("게스트 규칙이 꺼져 있으면 메일 복구한 게스트 세션의 비밀번호 변경은 토큰 없이 넘긴다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestRecoverySession}}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, nil, nil, ""), jsonType, passwordChange))
	})
}

func TestProcessGuestSettingsRuleOrder(t *testing.T) {
	t.Run("쿼리 문자열에 값을 둔 게스트 세션의 설정 제출은 whoami도 siteverify도 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertUnreadableBody(t, submitWith(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest")(), "POST", settingsPath+"&traits.name=x", jsonType, `{"method":"profile"}`,
			"x-session-token", "st", "x-turnstile-token", "t"))
		require.Empty(t, kratos.calls(), "whoami 요청")
		require.Empty(t, sv.calls(), "siteverify 요청")
	})
	t.Run("값을 쿼리 문자열에 둔 설정 GET은 토큰이 있어도 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		resp := exchange(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest")(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", "GET", ":path", settingsPath+"&method=profile&traits.name=x", "x-session-token", "st", "x-turnstile-token", "t"),
			EndOfStream: true,
		}}})
		assertUnreadableBody(t, resp)
		require.Empty(t, kratos.calls(), "whoami 요청")
		require.Empty(t, sv.calls(), "siteverify 요청")
	})
	t.Run("본문의 표현 규칙에 걸리는 게스트 세션의 profile 제출은 whoami를 묻지 않고 400으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		assertUnreadableBody(t, submitWith(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")(), "POST", settingsPath, jsonType,
			`{"method":"profile","traits.name":"x"}`, "x-session-token", "st", "x-turnstile-token", "t"))
		require.Empty(t, kratos.calls(), "whoami 요청")
	})
	t.Run("같은 게스트 identity의 profile 제출은 10번까지 Turnstile을 확인하고 11번째는 siteverify를 부르지 않고 한도 10의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, l, "guest")
		for i := range 10 {
			assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t"+strconv.Itoa(i)))
		}
		resp := submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t10")
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "11번째: %v", resp)
		require.Equal(t, "10", rateLimitLimit(resp), "11번째: %v", resp)
		require.Len(t, sv.calls(), 10, "siteverify 요청")
	})
	t.Run("Turnstile로 거절한 profile 제출도 identity로 세어 10번 거절한 뒤 11번째는 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, l, "guest")
		for range 10 {
			assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st"))
		}
		resp := submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t")
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "11번째: %v", resp)
	})
}

func TestProcessGuestSettingsHandle(t *testing.T) {
	for _, c := range []struct{ name, contentType, body string }{
		{"JSON", jsonType, `{"method":"profile","traits":{"handle":"h","name":"철수"}}`},
		{"폼", formType, "method=profile&traits.handle=h&traits.name=%EC%B2%A0%EC%88%98"},
		{"대문자 handle", jsonType, `{"method":"profile","traits":{"handle":"H","name":"철수"}}`},
		{"앞뒤 공백이 있는 handle", jsonType, `{"method":"profile","traits":{"handle":" h\t","name":"철수"}}`},
		{"폼의 대문자 키", formType, "method=profile&Traits.Handle=h&traits.name=x"},
	} {
		t.Run("게스트 세션이 "+c.name+"로 같은 handle을 보내면 이름 변경을 전달한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
			assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), c.contentType, c.body, "x-turnstile-token", "t"))
		})
	}
	for _, c := range []struct{ name, contentType, body string }{
		{"게스트 도메인의 다른 handle", jsonType, `{"method":"profile","traits":{"handle":"other@guest.invalid","name":"철수"}}`},
		{"다른 도메인의 handle", jsonType, `{"method":"profile","traits":{"handle":"h@example.com","name":"철수"}}`},
		{"폼의 다른 handle", formType, "method=profile&traits.handle=other%40guest.invalid&traits.name=x"},
		{"handle이 없는 traits", jsonType, `{"method":"profile","traits":{"name":"철수"}}`},
		{"traits가 없는 본문", jsonType, `{"method":"profile"}`},
		{"문자열이 아닌 handle", jsonType, `{"method":"profile","traits":{"handle":["h"],"name":"철수"}}`},
		{"null handle", jsonType, `{"method":"profile","traits":{"handle":null,"name":"철수"}}`},
		{"폼의 handle이 없는 본문", formType, "method=profile&traits.name=x"},
	} {
		t.Run("게스트 세션이 "+c.name+"을 보내면 siteverify를 호출하지 않고 403 guest_handle_immutable로 응답한다", func(t *testing.T) {
			kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
			assertHandleImmutable(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), c.contentType, c.body, "x-turnstile-token", "t"))
			require.Len(t, kratos.calls(), 1, "whoami 요청")
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
}

func TestProcessGuestSettingsHandleOrder(t *testing.T) {
	for _, body := range []string{
		`{"method":"profile","traits":{"handle":"h","Handle":"other@guest.invalid","name":"x"}}`,
	} {
		t.Run("handle이 중복된 게스트 세션의 제출 "+body+"은 whoami를 호출하지 않고 400으로 응답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
			assertUnreadableBody(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
			require.Empty(t, kratos.calls())
		})
	}
	t.Run("handle이 없는 게스트 세션의 profile 제출은 403 settings_require_email_recovery로 응답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": `{"identity":{"id":"g","schema_id":"guest","traits":{"name":"민수"}}}`}}
		assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
	})
	t.Run("게스트 규칙을 켜도 메일 복구한 회원 세션의 비밀번호 변경은 handle을 검사하지 않고 전달한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": memberRecovery}}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, passwordChange))
	})
	t.Run("handle 변경을 거부한 제출은 identity별로 집계하지 않아 15번 거부한 뒤에도 같은 handle의 제출을 전달한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, l, "guest")
		for i := range 15 {
			assertHandleImmutable(t, sessionSubmit(t, stream, jsonType, `{"method":"profile","traits":{"handle":"x`+strconv.Itoa(i)+`@guest.invalid","name":"x"}}`, "x-turnstile-token", "r"+strconv.Itoa(i)))
		}
		assertForwarded(t, sessionSubmit(t, stream, jsonType, guestRename, "x-turnstile-token", "ok"))
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
}
