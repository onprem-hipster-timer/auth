package extproctest

import (
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	"github.com/stretchr/testify/require"
)

func TestProcessResponseModes(t *testing.T) {
	for _, path := range []string{"/identity/self-service/login?flow=a", "/identity/self-service/login/api"} {
		t.Run("POST "+path+" 요청 헤더의 답은 응답 헤더와 응답 본문을 받지 않는다", func(t *testing.T) {
			resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", path, jsonType, false))
			require.NotNil(t, resp.GetRequestHeaders(), "거절함: %v", resp)
			mode := resp.GetModeOverride()
			require.Equal(t, extprocconfigv3.ProcessingMode_DEFAULT, mode.GetResponseHeaderMode(), "처리 모드 %v", mode)
			require.Equal(t, extprocconfigv3.ProcessingMode_NONE, mode.GetResponseBodyMode(), "처리 모드 %v", mode)
		})
	}
	for _, path := range []string{"/identity/self-service/registration?flow=a", "/identity/self-service/recovery?flow=a"} {
		t.Run("메일 제출 POST "+path+"는 응답 헤더만 받고 응답 본문은 받지 않는다", func(t *testing.T) {
			resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", path, jsonType, false))
			mode := resp.GetModeOverride()
			require.Equal(t, extprocconfigv3.ProcessingMode_SEND, mode.GetResponseHeaderMode(), "처리 모드 %v", mode)
			require.Equal(t, extprocconfigv3.ProcessingMode_NONE, mode.GetResponseBodyMode(), "처리 모드 %v", mode)
		})
	}
}
