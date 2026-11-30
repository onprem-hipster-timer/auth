package extproctest

import (
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	"github.com/stretchr/testify/require"
)

func TestProcessOIDCBody(t *testing.T) {
	t.Run("소셜 가입 제출은 본문을 모아 받고 traits.email을 뺀 본문으로 바꾼다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("POST", "/identity/self-service/registration?flow=a", jsonType, false))
		require.Equal(t, extprocconfigv3.ProcessingMode_BUFFERED, resp.GetModeOverride().GetRequestBodyMode(), "본문을 모아 받지 않음: %v", resp)
		resp = exchange(t, stream, requestBody(`{"method":"oidc","traits":{"email":"a@b.c"}}`))
		common := resp.GetRequestBody().GetResponse()
		require.Equal(t, `{"method":"oidc","traits":{}}`, string(common.GetBodyMutation().GetBody()))
		set := common.GetHeaderMutation().GetSetHeaders()
		require.Len(t, set, 1, "헤더 %v", set)
		require.Equal(t, "content-length", set[0].GetHeader().GetKey())
		require.Equal(t, "29", string(set[0].GetHeader().GetRawValue()))
	})
	t.Run("비밀번호 로그인 제출은 본문을 바꾸지 않는다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/login", formType, false))
		resp := exchange(t, stream, requestBody("method=password&identifier=a&traits.email=b"))
		common := resp.GetRequestBody().GetResponse()
		require.NotNil(t, resp.GetRequestBody(), "본문을 바꿈: %v", resp)
		require.Nil(t, common.GetBodyMutation(), "본문을 바꿈: %v", resp)
		require.Nil(t, common.GetHeaderMutation(), "본문을 바꿈: %v", resp)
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
		require.NotNil(t, resp.GetRequestHeaders(), "넘기지 않음: %v", resp)
		require.Equal(t, extprocconfigv3.ProcessingMode_NONE, resp.GetModeOverride().GetRequestBodyMode(), "넘기지 않음: %v", resp)
	})
	t.Run("가입 GET은 본문을 보지 않는다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("GET", "/identity/self-service/registration?flow=a", jsonType, true))
		require.Equal(t, extprocconfigv3.ProcessingMode_NONE, resp.GetModeOverride().GetRequestBodyMode(), "본문을 봄: %v", resp)
	})
}
