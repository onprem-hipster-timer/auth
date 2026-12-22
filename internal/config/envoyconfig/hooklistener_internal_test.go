package envoyconfig

import (
	"net/http"
	"testing"

	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

var testHook = &KratosHook{URL: "https://app.example.com:8443/internal/kratos", Audience: "app-kratos-hook", ClientID: "kratos-hook"}

// hookListener는 s로 만든 설정의 훅 리스너다. 없으면 nil이다.
func hookListener(s Settings) *listenerv3.Listener {
	for _, l := range bootstrap(s).GetStaticResources().GetListeners() {
		if l.GetName() == hookName {
			return l
		}
	}
	return nil
}

// bootstrapCluster는 s로 만든 설정의 name 클러스터다. 없으면 nil이다.
func bootstrapCluster(s Settings, name string) *clusterv3.Cluster {
	for _, c := range bootstrap(s).GetStaticResources().GetClusters() {
		if c.GetName() == name {
			return c
		}
	}
	return nil
}

// hookExtProc는 훅 리스너의 ext_proc 필터 설정이다.
func hookExtProc(t *testing.T, m *hcmv3.HttpConnectionManager) *extprocv3.ExternalProcessor {
	t.Helper()
	for _, f := range m.GetHttpFilters() {
		if f.GetName() == httpfilter.ExtProcName {
			var p extprocv3.ExternalProcessor
			require.NoError(t, f.GetTypedConfig().UnmarshalTo(&p))
			return &p
		}
	}
	require.Fail(t, "ext_proc 필터가 없음")
	return nil
}

func TestHookListener(t *testing.T) {
	t.Run("KratosHook이 없으면 훅 리스너와 애플리케이션 클러스터, hook-client 클러스터가 없다", func(t *testing.T) {
		require.Nil(t, hookListener(Settings{}))
		require.Nil(t, bootstrapCluster(Settings{}, hookTargetName))
		require.Nil(t, bootstrapCluster(Settings{}, cluster.HookClientName))
	})
	t.Run("훅 리스너는 루프백 주소의 layout.KratosHookListenPort에서 받는다", func(t *testing.T) {
		l := hookListener(Settings{KratosHook: testHook})
		require.NotNil(t, l)
		require.Equal(t, cluster.SocketAddress("127.0.0.1", layout.KratosHookListenPort).String(), l.GetAddress().String())
	})
	m := hookManager(testHook)
	t.Run("필터는 경로 기록, 본문 상한, hook-client, 전달 순서이고 리스너 이름으로 접근 로그를 남긴다", func(t *testing.T) {
		require.Equal(t, []string{
			accesslog.PathRecorder().GetName(), httpfilter.BufferName, httpfilter.ExtProcName, httpfilter.Router().GetName(),
		}, filterNames(m))
		require.Equal(t, accesslog.Config(hookName)[0].String(), m.GetAccessLog()[0].String())
	})
	t.Run("훅 경로마다 POST만 KRATOS_HOOK_URL의 경로 뒤에 붙여 애플리케이션 호스트로 전달하고 나머지는 404다", func(t *testing.T) {
		routes := m.GetRouteConfig().GetVirtualHosts()[0].GetRoutes()
		paths := kratosconfig.WebHookPaths()
		require.Len(t, routes, len(paths)+1)
		for i, p := range paths {
			r := routes[i]
			require.Equal(t, p, r.GetMatch().GetPath())
			require.Equal(t, ":method", r.GetMatch().GetHeaders()[0].GetName())
			require.Equal(t, http.MethodPost, r.GetMatch().GetHeaders()[0].GetStringMatch().GetExact())
			require.Equal(t, hookTargetName, r.GetRoute().GetCluster())
			require.Equal(t, "/internal/kratos"+p, r.GetRoute().GetPrefixRewrite())
			require.Equal(t, "app.example.com:8443", r.GetRoute().GetHostRewriteLiteral())
			require.Equal(t, layout.KratosHookResponseTimeout, r.GetRoute().GetTimeout().AsDuration())
		}
		last := routes[len(routes)-1]
		require.Equal(t, "/", last.GetMatch().GetPrefix())
		require.Equal(t, uint32(http.StatusNotFound), last.GetDirectResponse().GetStatus())
	})
}

func TestHookAuthorization(t *testing.T) {
	m := hookManager(testHook)
	t.Run("hook-client에 요청 헤더만 보내고, 닿지 않거나 답이 늦으면 전달하지 않는다", func(t *testing.T) {
		p := hookExtProc(t, m)
		require.Equal(t, cluster.HookClientName, p.GetGrpcService().GetEnvoyGrpc().GetClusterName())
		require.False(t, p.GetFailureModeAllow())
		require.Equal(t, &extprocv3.ProcessingMode{
			RequestHeaderMode:   extprocv3.ProcessingMode_SEND,
			ResponseHeaderMode:  extprocv3.ProcessingMode_SKIP,
			RequestBodyMode:     extprocv3.ProcessingMode_NONE,
			ResponseBodyMode:    extprocv3.ProcessingMode_NONE,
			RequestTrailerMode:  extprocv3.ProcessingMode_SKIP,
			ResponseTrailerMode: extprocv3.ProcessingMode_SKIP,
		}, p.GetProcessingMode())
		require.False(t, p.GetAllowModeOverride())
		require.Equal(t, layout.HookTokenMessageTimeout, p.GetMessageTimeout().AsDuration())
		require.Greater(t, layout.HookTokenMessageTimeout, layout.HookTokenTimeout)
	})
	t.Run("훅 경로는 hook-client에 묻고, 404로 응답하는 나머지 요청은 묻지 않는다", func(t *testing.T) {
		routes := m.GetRouteConfig().GetVirtualHosts()[0].GetRoutes()
		for _, r := range routes[:len(routes)-1] {
			require.Empty(t, r.GetTypedPerFilterConfig(), r.GetMatch().GetPath())
		}
		var perRoute extprocv3.ExtProcPerRoute
		require.NoError(t, routes[len(routes)-1].GetTypedPerFilterConfig()[httpfilter.ExtProcName].UnmarshalTo(&perRoute))
		require.True(t, perRoute.GetDisabled())
	})
	t.Run("hook-client 클러스터는 루프백 주소의 layout.HookClientPort로 HTTP/2 연결하고 gRPC 상태 확인으로 검사한다", func(t *testing.T) {
		c := bootstrapCluster(Settings{KratosHook: testHook}, cluster.HookClientName)
		require.NotNil(t, c)
		addr := c.GetLoadAssignment().GetEndpoints()[0].GetLbEndpoints()[0].GetEndpoint().GetAddress()
		require.Equal(t, cluster.SocketAddress("127.0.0.1", layout.HookClientPort).String(), addr.String())
		require.Contains(t, c.GetTypedExtensionProtocolOptions(), "envoy.extensions.upstreams.http.v3.HttpProtocolOptions")
		require.Len(t, c.GetHealthChecks(), 1)
		require.NotNil(t, c.GetHealthChecks()[0].GetGrpcHealthCheck())
	})
	t.Run("애플리케이션 클러스터는 KRATOS_HOOK_URL의 호스트와 포트로 TLS 연결한다", func(t *testing.T) {
		c := hookCluster(testHook)
		addr := c.GetLoadAssignment().GetEndpoints()[0].GetLbEndpoints()[0].GetEndpoint().GetAddress().GetSocketAddress()
		require.Equal(t, "app.example.com", addr.GetAddress())
		require.Equal(t, uint32(8443), addr.GetPortValue())
		require.NotNil(t, c.GetTransportSocket())
		require.Equal(t, layout.KratosHookConnectTimeout, c.GetConnectTimeout().AsDuration())
	})
}
