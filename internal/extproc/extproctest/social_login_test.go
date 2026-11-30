package extproctest

import (
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
)

func TestProcessOIDCBody(t *testing.T) {
	t.Run("소셜 가입 제출은 본문을 모아 받고 traits.email을 뺀 본문으로 바꾼다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("POST", "/identity/self-service/registration?flow=a", jsonType, false))
		if resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED {
			t.Fatalf("본문을 모아 받지 않음: %v", resp)
		}
		resp = exchange(t, stream, requestBody(`{"method":"oidc","traits":{"email":"a@b.c"}}`))
		common := resp.GetRequestBody().GetResponse()
		if got := common.GetBodyMutation().GetBody(); string(got) != `{"method":"oidc","traits":{}}` {
			t.Fatalf("본문이 다름: %q", got)
		}
		set := common.GetHeaderMutation().GetSetHeaders()
		if len(set) != 1 || set[0].GetHeader().GetKey() != "content-length" || string(set[0].GetHeader().GetRawValue()) != "29" {
			t.Fatalf("Content-Length가 다름: %v", set)
		}
	})
	t.Run("비밀번호 로그인 제출은 본문을 바꾸지 않는다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/login", formType, false))
		resp := exchange(t, stream, requestBody("method=password&identifier=a&traits.email=b"))
		if common := resp.GetRequestBody().GetResponse(); resp.GetRequestBody() == nil || common.GetBodyMutation() != nil || common.GetHeaderMutation() != nil {
			t.Fatalf("본문을 바꿈: %v", resp)
		}
	})
	t.Run("깨진 JSON 소셜 제출은 400 invalid_request_body로 답한다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		exchange(t, stream, requestHeaders("PUT", "/identity/self-service/login", jsonType, false))
		assertUnreadableBody(t, exchange(t, stream, requestBody(`{"method":`)))
	})
	t.Run("본문 없는 JSON 로그인 제출은 빈 본문으로 보고 400으로 답한다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		assertUnreadableBody(t, exchange(t, stream, requestHeaders("POST", "/identity/self-service/login", jsonType, true)))
	})
	t.Run("본문 없는 폼 로그인 제출은 본문을 기다리지 않고 넘긴다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("POST", "/identity/self-service/login", formType, true))
		if resp.GetRequestHeaders() == nil || resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_NONE {
			t.Fatalf("넘기지 않음: %v", resp)
		}
	})
	t.Run("가입 GET은 본문을 보지 않는다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("GET", "/identity/self-service/registration?flow=a", jsonType, true))
		if resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_NONE {
			t.Fatalf("본문을 봄: %v", resp)
		}
	})
}
