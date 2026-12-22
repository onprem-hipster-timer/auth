package envoyconfig

import (
	"strconv"
	"testing"
	"time"

	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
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

func TestListenerClientAddress(t *testing.T) {
	for _, hops := range []uint32{0, 1, 2} {
		t.Run("앞단 프록시 수 "+strconv.Itoa(int(hops))+"는 연결한 쪽 주소 설정과 함께 xff_num_trusted_hops에 들어가고 그 밖의 헤더 처리는 Envoy 기본값이다", func(t *testing.T) {
			manager := publicManager(t, Settings{TrustedProxyHops: hops})
			require.True(t, manager.GetUseRemoteAddress().GetValue())
			require.Equal(t, hops, manager.GetXffNumTrustedHops())
			require.False(t, manager.GetSkipXffAppend())
			require.Empty(t, manager.GetOriginalIpDetectionExtensions())
			require.Empty(t, manager.GetEarlyHeaderMutationExtensions())
			require.Nil(t, manager.GetInternalAddressConfig())
			require.False(t, manager.GetPreserveExternalRequestId())
		})
	}
}

func TestBootstrapAdminClusters(t *testing.T) {
	jwt := &AdminJWT{Issuer: "https://i.example.com", JWKSURI: "https://i.example.com/jwks", Audience: "a", Subjects: []string{"s"}}
	names := func(s Settings) []string {
		var out []string
		for _, c := range bootstrap(s).GetStaticResources().GetClusters() {
			out = append(out, c.GetName())
		}
		return out
	}
	for name, s := range map[string]Settings{"관리 리스너를 켜면": {AdminListener: true}, "토큰으로 보호하는 관리 경로를 켜면": {AdminJWT: jwt}} {
		t.Run(name+" Kratos 관리 API와 Hydra 관리 API 클러스터를 둔다", func(t *testing.T) {
			require.Subset(t, names(s), []string{"kratos_admin", "hydra_admin"})
		})
	}
	t.Run("관리 경로가 없으면 관리 API 클러스터를 두지 않는다", func(t *testing.T) {
		require.NotContains(t, names(Settings{}), "kratos_admin")
		require.NotContains(t, names(Settings{}), "hydra_admin")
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
	t.Run("공개 리스너의 필터는 경로 기록, 상태 확인, 출처 확인, CORS, 토큰 확인, 본문, 주소별 제한, policy 서비스, 식별자별 제한, 준비 상태 요청 제한, 프로세스 상태 확인, Kratos 준비 확인, 전달 순서다", func(t *testing.T) {
		names := filterNames(publicManager(t, Settings{
			OriginHeader: "x-o", OriginValue: "v", CORSOrigins: []string{"https://a.example.com"}, AdminJWT: jwt, RateLimit: rl,
		}))
		require.Equal(t, []string{
			accesslog.PathRecorder().GetName(), httpfilter.Health(false, false).GetName(), "origin", httpfilter.CORSName,
			"envoy.filters.http.jwt_authn", "admin_subject", httpfilter.BufferName, httpfilter.AddressLimitName,
			httpfilter.ExtProcName, httpfilter.IdentifierLimitName, httpfilter.ReadyLimitName, httpfilter.ReadyAliveName,
			httpfilter.ReadyKratosName, httpfilter.Router().GetName(),
		}, names)
	})
	t.Run("요청 제한을 켜면 두 제한 필터에 값을 넘기고 policy 서비스가 넘긴 키를 받는다", func(t *testing.T) {
		manager := publicManager(t, Settings{RateLimit: rl})
		filters := map[string]string{}
		for _, f := range manager.GetHttpFilters() {
			filters[f.GetName()] = f.String()
		}
		require.Equal(t, httpfilter.AddressLimit(7, 30*time.Second).String(), filters[httpfilter.AddressLimitName])
		require.Equal(t, httpfilter.IdentifierLimit(3, 30*time.Second).String(), filters[httpfilter.IdentifierLimitName])
		require.Equal(t, httpfilter.ExtProc(true).String(), filters[httpfilter.ExtProcName])
	})
	t.Run("요청 제한을 끄면 주소별, 식별자별 제한 필터가 없고 policy 서비스가 넘긴 키를 받지 않는다", func(t *testing.T) {
		manager := publicManager(t, Settings{})
		require.NotContains(t, filterNames(manager), httpfilter.AddressLimitName)
		require.NotContains(t, filterNames(manager), httpfilter.IdentifierLimitName)
		require.Contains(t, filterNames(manager), httpfilter.ExtProcName)
		for _, f := range manager.GetHttpFilters() {
			if f.GetName() == httpfilter.ExtProcName {
				require.Equal(t, httpfilter.ExtProc(false).String(), f.String())
			}
		}
	})
	t.Run("요청 제한을 켜거나 꺼도 제한 응답과 상태 확인 응답의 본문을 바꾼다", func(t *testing.T) {
		for _, s := range []Settings{{}, {RateLimit: rl}} {
			require.Equal(t, httpfilter.LocalReplies().String(), publicManager(t, s).GetLocalReplyConfig().String())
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
