package extproctest

import (
	"net/url"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"
)

func TestProcessGuestRuleScope(t *testing.T) {
	t.Run("게스트 규칙이 꺼져 있으면 게스트 handle 로그인도 토큰 없이 넘긴다", func(t *testing.T) {
		assertForwarded(t, submitWith(t, open(t, &fakeCourier{}), "POST", loginPath, jsonType, guestPassword(guestHandle)))
	})
	t.Run("게스트 규칙을 켜도 게스트 주소의 복구 제출은 Turnstile 없이 400 address_not_accepted로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		assertAddressNotAccepted(t, submitWith(t, newGuestStreams(t, sv)(), "POST", "/identity/self-service/recovery?flow=a", jsonType,
			`{"method":"code","email":"x@guest.invalid"}`, "x-turnstile-token", "t"))
		require.Empty(t, sv.calls(), "siteverify 요청")
	})
	t.Run("게스트 규칙을 켜도 가입 제출의 게스트 주소는 Turnstile 없이 넘긴다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newGuestStreams(t, sv)(), "POST", "/identity/self-service/registration?flow=a", jsonType,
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
			assertUnreadableBody(t, submitWith(t, newGuestStreams(t, sv)(), "POST", loginPath, b.contentType, b.body, "x-turnstile-token", "t"))
			assertNoSiteverify(t, sv)
		}
	})
	t.Run("쿼리 문자열에 게스트 handle을 둔 로그인은 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		assertUnreadableBody(t, submitWith(t, newGuestStreams(t, sv)(), "POST", loginPath+"&identifier="+url.QueryEscape(guestHandle), jsonType,
			`{"method":"password","password":"1234"}`, "x-turnstile-token", "t"))
		assertNoSiteverify(t, sv)
	})
	t.Run("값을 쿼리 문자열에 둔 로그인 GET은 토큰이 있어도 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		sv := &siteverify{}
		resp := exchange(t, newGuestStreams(t, sv)(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", "GET", ":path", loginPath+"&method=password&identifier="+url.QueryEscape(guestHandle)+"&password=1234", "x-turnstile-token", "t"),
			EndOfStream: true,
		}}})
		assertUnreadableBody(t, resp)
		assertNoSiteverify(t, sv)
	})
}
