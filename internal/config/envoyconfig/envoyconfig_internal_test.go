package envoyconfig

import (
	"testing"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	headermutationv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/http/early_header_mutation/header_mutation/v3"
	customheaderv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/http/original_ip_detection/custom_header/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func publicManager(t *testing.T, s Settings) *hcmv3.HttpConnectionManager {
	t.Helper()
	var manager hcmv3.HttpConnectionManager
	typed := listener(s).GetFilterChains()[0].GetFilters()[0].GetTypedConfig()
	require.NoError(t, typed.UnmarshalTo(&manager))
	return &manager
}

// removedEarly는 manager가 다른 처리보다 먼저 지우는 요청 헤더다.
func removedEarly(t *testing.T, manager *hcmv3.HttpConnectionManager) []string {
	t.Helper()
	var names []string
	for _, ext := range manager.GetEarlyHeaderMutationExtensions() {
		var m headermutationv3.HeaderMutation
		require.NoError(t, ext.GetTypedConfig().UnmarshalTo(&m))
		for _, mutation := range m.GetMutations() {
			names = append(names, mutation.GetRemove())
		}
	}
	return names
}

func TestListenerClientAddress(t *testing.T) {
	for name, s := range map[string]Settings{"기본 설정": {}, "관리 리스너를 켠 설정": {AdminListener: true}} {
		t.Run(name+"의 공개 리스너는 연결한 쪽 주소를 클라이언트 주소로 쓰고 X-Forwarded-For에 주소를 덧붙이지 않는다", func(t *testing.T) {
			manager := publicManager(t, s)
			require.True(t, manager.GetUseRemoteAddress().GetValue())
			require.True(t, manager.GetSkipXffAppend())
			require.Zero(t, manager.GetXffNumTrustedHops())
			require.Empty(t, manager.GetOriginalIpDetectionExtensions())
			require.Empty(t, manager.GetEarlyHeaderMutationExtensions())
		})
	}
	t.Run("클라이언트 주소 헤더를 정하면 그 헤더로 주소를 정하고 연결한 쪽 주소 설정은 두지 않는다", func(t *testing.T) {
		manager := publicManager(t, Settings{ClientIPHeader: "x-client-ip"})
		require.False(t, manager.GetUseRemoteAddress().GetValue())
		require.Zero(t, manager.GetXffNumTrustedHops())
		detections := manager.GetOriginalIpDetectionExtensions()
		require.Len(t, detections, 1)
		var custom customheaderv3.CustomHeaderConfig
		require.NoError(t, detections[0].GetTypedConfig().UnmarshalTo(&custom))
		require.Equal(t, "x-client-ip", custom.GetHeaderName())
		require.Nil(t, custom.GetRejectWithStatus(), "헤더가 없거나 IP가 아니어도 거절하지 않는다")
		require.False(t, custom.GetAllowExtensionToSetAddressAsTrusted())
	})
	t.Run("클라이언트 주소 헤더를 정하면 받은 x-request-id, X-Forwarded-Proto, x-envoy-* 헤더를 먼저 지운다", func(t *testing.T) {
		require.ElementsMatch(t, receivedHeaders, removedEarly(t, publicManager(t, Settings{ClientIPHeader: "x-client-ip"})))
		require.Contains(t, receivedHeaders, "x-request-id")
		require.Contains(t, receivedHeaders, "x-forwarded-proto")
		require.Contains(t, receivedHeaders, "x-envoy-original-path")
	})
	t.Run("클라이언트 주소 헤더가 먼저 지우는 헤더와 이름이 같으면 그 헤더는 지우지 않는다", func(t *testing.T) {
		removed := removedEarly(t, publicManager(t, Settings{ClientIPHeader: "x-envoy-external-address"}))
		require.NotContains(t, removed, "x-envoy-external-address")
		require.Len(t, removed, len(receivedHeaders)-1)
	})
}

func TestRoutesClientAddressHeaders(t *testing.T) {
	for name, s := range map[string]Settings{
		"기본 설정": {}, "클라이언트 주소 헤더를 정한 설정": {ClientIPHeader: "x-client-ip"},
		"출처 확인 헤더를 정한 설정": {OriginHeader: "x-origin-verify", OriginValue: "v"},
	} {
		t.Run(name+"은 모든 경로에서 클라이언트 주소 헤더를 지우고 true-client-ip를 Envoy가 정한 주소로 바꾼다", func(t *testing.T) {
			hosts := routes(s).GetVirtualHosts()
			require.Len(t, hosts, 1)
			host := hosts[0]
			require.Subset(t, host.GetRequestHeadersToRemove(), layout.ClientAddressHeaders)
			require.Contains(t, layout.ClientAddressHeaders, layout.ClientAddressHeader)
			add := host.GetRequestHeadersToAdd()
			require.Len(t, add, 1)
			require.Equal(t, layout.ClientAddressHeader, add[0].GetHeader().GetKey())
			require.Equal(t, "%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%", add[0].GetHeader().GetValue())
			require.Equal(t, corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD, add[0].GetAppendAction())
			if s.OriginHeader != "" {
				require.Contains(t, host.GetRequestHeadersToRemove(), s.OriginHeader)
			}
		})
	}
}
