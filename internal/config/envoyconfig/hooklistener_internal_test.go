package envoyconfig

import (
	"net/http"
	"testing"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	credentialv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/credential_injector/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	oauth2v3 "github.com/envoyproxy/go-control-plane/envoy/extensions/http/injected_credentials/oauth2/v3"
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

// hookOAuth2는 훅 리스너의 Authorization 필터 설정과 그 안의 OAuth2 설정이다.
func hookOAuth2(t *testing.T, m *hcmv3.HttpConnectionManager) (*credentialv3.CredentialInjector, *oauth2v3.OAuth2) {
	t.Helper()
	for _, f := range m.GetHttpFilters() {
		if f.GetName() != hookInjectorFilter {
			continue
		}
		var injector credentialv3.CredentialInjector
		require.NoError(t, f.GetTypedConfig().UnmarshalTo(&injector))
		var token oauth2v3.OAuth2
		require.NoError(t, injector.GetCredential().GetTypedConfig().UnmarshalTo(&token))
		return &injector, &token
	}
	require.Fail(t, "Authorization 필터가 없음")
	return nil, nil
}

func TestHookListener(t *testing.T) {
	t.Run("KratosHook이 없으면 훅 리스너와 애플리케이션 클러스터, 노드 id가 없다", func(t *testing.T) {
		require.Nil(t, hookListener(Settings{}))
		for _, c := range bootstrap(Settings{}).GetStaticResources().GetClusters() {
			require.NotEqual(t, hookTargetName, c.GetName())
		}
		require.Nil(t, bootstrap(Settings{}).GetNode())
	})
	t.Run("훅 리스너는 루프백 주소의 layout.KratosHookListenPort에서 받는다", func(t *testing.T) {
		l := hookListener(Settings{KratosHook: testHook})
		require.NotNil(t, l)
		require.Equal(t, cluster.SocketAddress("127.0.0.1", layout.KratosHookListenPort).String(), l.GetAddress().String())
	})
	m := hookManager(testHook)
	t.Run("필터는 경로 기록, 본문 상한, Authorization 넣기, 전달 순서이고 리스너 이름으로 접근 로그를 남긴다", func(t *testing.T) {
		require.Equal(t, []string{
			accesslog.PathRecorder().GetName(), httpfilter.BufferName, hookInjectorFilter, httpfilter.Router().GetName(),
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

func TestHookInjector(t *testing.T) {
	m := hookManager(testHook)
	t.Run("받은 Authorization은 바꾸고, 토큰이 없으면 전달하지 않는다", func(t *testing.T) {
		injector, _ := hookOAuth2(t, m)
		require.True(t, injector.GetOverwrite())
		require.False(t, injector.GetAllowRequestWithoutCredential())
	})
	t.Run("토큰은 Hydra 공개 API의 토큰 엔드포인트에서 client_secret_post와 audience로 받는다", func(t *testing.T) {
		_, token := hookOAuth2(t, m)
		require.Equal(t, "http://127.0.0.1:4444/oauth2/token", token.GetTokenEndpoint().GetUri())
		require.Equal(t, cluster.HydraName, token.GetTokenEndpoint().GetCluster())
		require.Equal(t, layout.HookTokenTimeout, token.GetTokenEndpoint().GetTimeout().AsDuration())
		credentials := token.GetClientCredentials()
		require.Equal(t, "kratos-hook", credentials.GetClientId())
		require.Equal(t, oauth2v3.OAuth2_URL_ENCODED_BODY, credentials.GetAuthType())
		require.Equal(t, hookSecretName, credentials.GetClientSecret().GetName())
		require.Equal(t, "/hook-client/client-secret.json", credentials.GetClientSecret().GetSdsConfig().GetPathConfigSource().GetPath())
		require.Equal(t, corev3.ApiVersion_V3, credentials.GetClientSecret().GetSdsConfig().GetResourceApiVersion())
		require.Len(t, token.GetEndpointParams(), 1)
		require.Equal(t, "audience", token.GetEndpointParams()[0].GetName())
		require.Equal(t, "app-kratos-hook", token.GetEndpointParams()[0].GetValue())
		require.Empty(t, token.GetScopes())
		require.Equal(t, layout.HookTokenRetryInterval, token.GetTokenFetchRetryInterval().AsDuration())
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
