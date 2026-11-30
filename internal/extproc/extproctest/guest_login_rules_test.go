package extproctest

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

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
