package extproctest

import (
	"net/url"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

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
