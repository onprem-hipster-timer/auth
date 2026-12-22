package envoyconfig

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	internallistenerv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/bootstrap/internal_listener/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// aliveListener는 layout.ReadyPath 요청의 httpfilter.ReadyAlive가 묻는 내부 리스너다. 모든 요청에 layout.AlivePath와 같은 조건으로
// 답한다. 포트를 열지 않아 같은 Envoy의 cluster.Alive로만 연결할 수 있다. 접근 로그는 공개 리스너가 남기므로 두지 않는다.
func aliveListener(s Settings) *listenerv3.Listener {
	l := httpListener(cluster.AliveName, nil, &hcmv3.HttpConnectionManager{
		StatPrefix: cluster.AliveName,
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{
			RouteConfig: &routev3.RouteConfiguration{Name: cluster.AliveName},
		},
		HttpFilters: []*hcmv3.HttpFilter{
			httpfilter.HealthAnyPath(s.KratosHook != nil, s.ClientIDMetadata),
			httpfilter.RequestBodyLimit(),
			httpfilter.Router(),
		},
	})
	l.ListenerSpecifier = &listenerv3.Listener_InternalListener{
		InternalListener: &listenerv3.Listener_InternalListenerConfig{},
	}
	return l
}

// internalListeners는 내부 리스너로 연결할 수 있게 하는 부트스트랩 확장이다.
func internalListeners() *corev3.TypedExtensionConfig {
	return &corev3.TypedExtensionConfig{
		Name:        "envoy.bootstrap.internal_listener",
		TypedConfig: typedconfig.Any(&internallistenerv3.InternalListener{}),
	}
}
