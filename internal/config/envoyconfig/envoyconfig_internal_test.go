package envoyconfig

import (
	"testing"

	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"github.com/stretchr/testify/require"
)

func TestListenerClientAddress(t *testing.T) {
	for name, s := range map[string]Settings{"기본 설정": {}, "관리 리스너를 켠 설정": {AdminListener: true}} {
		t.Run(name+"의 공개 리스너는 연결한 쪽 주소를 클라이언트 주소로 쓰고 X-Forwarded-For에 주소를 덧붙이지 않는다", func(t *testing.T) {
			var manager hcmv3.HttpConnectionManager
			typed := listener(s).GetFilterChains()[0].GetFilters()[0].GetTypedConfig()
			require.NoError(t, typed.UnmarshalTo(&manager))
			require.True(t, manager.GetUseRemoteAddress().GetValue())
			require.True(t, manager.GetSkipXffAppend())
			require.Zero(t, manager.GetXffNumTrustedHops())
		})
	}
}
