package envoyconfig

import (
	"net/netip"

	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/route"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// clientMetadataListener는 GET /<호스트>[:포트]/<경로>?<쿼리>를 https://<호스트>[:포트]/<경로>?<쿼리>로 전달하는 클라이언트 정보
// 리스너다. policy 서비스가 Client ID Metadata Document를, Hydra가 클라이언트의 키를 요청한다(route.ClientMetadata). 연결은 언제나
// proxy를 거친다. 경로와 쿼리는 정규화하지 않고 받은 글자 그대로 전달한다. 키 요청의 응답 본문은 다 받은 뒤에 넘기며, 리스너의 연결
// 버퍼(layout.ClientKeysMaxBytes)를 넘으면 500으로 응답한다. 요청 본문 상한 필터(httpfilter.RequestBodyLimit)는 응답을 모으는
// 상한까지 1 MiB로 올리므로 두지 않는다. 받는 쪽에 요청 ID를 보내지 않는다.
func clientMetadataListener(proxy netip.AddrPort) *listenerv3.Listener {
	manager := &hcmv3.HttpConnectionManager{
		StatPrefix:        route.ClientMetadataName,
		RequestTimeout:    durationpb.New(layout.RequestTimeout),
		GenerateRequestId: wrapperspb.Bool(false),
		RouteSpecifier:    &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: route.ClientMetadata()},
		HttpFilters: []*hcmv3.HttpFilter{
			accesslog.PathRecorder(), httpfilter.ClientMetadataHost(), httpfilter.ClientMetadataProxy(proxy),
			httpfilter.ClientMetadataBody(), httpfilter.Router(),
		},
		AccessLog: accesslog.Config(route.ClientMetadataName),
	}
	address := cluster.SocketAddress(layout.ClientMetadataListenHost, layout.ClientMetadataListenPort)
	l := httpListener(route.ClientMetadataName, address, manager)
	l.PerConnectionBufferLimitBytes = wrapperspb.UInt32(layout.ClientKeysMaxBytes)
	return l
}
