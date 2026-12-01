package envoyconfig

import (
	"testing"
	"time"

	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	headermutationv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/http/early_header_mutation/header_mutation/v3"
	customheaderv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/http/original_ip_detection/custom_header/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/adminlistener"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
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

func filterNames(manager *hcmv3.HttpConnectionManager) []string {
	var names []string
	for _, f := range manager.GetHttpFilters() {
		names = append(names, f.GetName())
	}
	return names
}

func TestListenerFilters(t *testing.T) {
	jwt := &AdminJWT{Issuer: "https://i.example.com", JWKSURI: "https://i.example.com/jwks", Audience: "a", Subjects: []string{"s"}}
	rl := &RateLimit{PerAddress: 7, PerIdentifier: 3, Window: 30 * time.Second}
	t.Run("공개 리스너의 필터는 경로 기록, 상태 확인, 출처 확인, CORS, 토큰 확인, 본문, 주소별 제한, policy 서비스, 식별자별 제한, 전달 순서다", func(t *testing.T) {
		names := filterNames(publicManager(t, Settings{
			OriginHeader: "x-o", OriginValue: "v", CORSOrigins: []string{"https://a.example.com"}, AdminJWT: jwt, RateLimit: rl,
		}))
		require.Equal(t, []string{
			accesslog.PathRecorder().GetName(), httpfilter.Health().GetName(), "origin", httpfilter.CORSName,
			"envoy.filters.http.jwt_authn", "admin_subject", httpfilter.BufferName, httpfilter.AddressLimitName,
			httpfilter.ExtProcName, httpfilter.IdentifierLimitName, httpfilter.Router().GetName(),
		}, names)
	})
	t.Run("요청 제한을 켜면 두 제한 필터에 값을 넘기고, 제한 응답 본문을 바꾸고, policy 서비스가 넘긴 키를 받는다", func(t *testing.T) {
		manager := publicManager(t, Settings{RateLimit: rl})
		filters := map[string]string{}
		for _, f := range manager.GetHttpFilters() {
			filters[f.GetName()] = f.String()
		}
		require.Equal(t, httpfilter.AddressLimit(7, 30*time.Second).String(), filters[httpfilter.AddressLimitName])
		require.Equal(t, httpfilter.IdentifierLimit(3, 30*time.Second).String(), filters[httpfilter.IdentifierLimitName])
		require.Equal(t, httpfilter.ExtProc(true).String(), filters[httpfilter.ExtProcName])
		require.Equal(t, httpfilter.RateLimitedReply().String(), manager.GetLocalReplyConfig().String())
	})
	t.Run("요청 제한을 끄면 제한 필터와 제한 응답 설정이 없고 policy 서비스가 넘긴 키를 받지 않는다", func(t *testing.T) {
		manager := publicManager(t, Settings{})
		require.NotContains(t, filterNames(manager), httpfilter.AddressLimitName)
		require.NotContains(t, filterNames(manager), httpfilter.IdentifierLimitName)
		require.Nil(t, manager.GetLocalReplyConfig())
		require.Contains(t, filterNames(manager), httpfilter.ExtProcName)
		for _, f := range manager.GetHttpFilters() {
			if f.GetName() == httpfilter.ExtProcName {
				require.Equal(t, httpfilter.ExtProc(false).String(), f.String())
			}
		}
	})
	t.Run("공개 리스너는 리스너 이름 ingress로 접근 로그를 남긴다", func(t *testing.T) {
		require.Equal(t, accesslog.Config(ingressName)[0].String(), publicManager(t, Settings{}).GetAccessLog()[0].String())
	})
	t.Run("관리 경로 토큰을 정하면 공개 리스너의 경로가 토큰을 확인하는 관리 경로로 시작한다", func(t *testing.T) {
		got := routes(Settings{AdminJWT: jwt}).GetVirtualHosts()[0].GetRoutes()
		want := adminlistener.TokenRoutes(jwt.Subjects)
		for i := range want {
			require.Equal(t, want[i].String(), got[i].String())
		}
	})
}
