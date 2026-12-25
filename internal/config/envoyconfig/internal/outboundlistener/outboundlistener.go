// Package outboundlistener는 policy 서비스와 Hydra의 요청을 받아 외부 주소로 전달하는 루프백 리스너(클라이언트 정보 리스너, DNS over
// HTTPS 리스너)의 HTTP 처리다. 응답 본문을 모으는 필터가 모을 수 있는 크기는 리스너의 연결 버퍼까지이고, 넘으면 500으로 응답한다. 요청 본문
// 상한 필터(httpfilter.RequestBodyLimit)는 그 상한까지 1 MiB로 올리므로 두지 않는다.
package outboundlistener

import (
	"net/netip"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/route"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ClientMetadata는 GET /<호스트>[:포트]/<경로>?<쿼리>를 https://<호스트>[:포트]/<경로>?<쿼리>로 전달하는 클라이언트 정보 리스너의 처리다.
// policy 서비스가 Client ID Metadata Document를, Hydra가 클라이언트의 키를 요청한다(route.ClientMetadata). 연결은 언제나 proxy를
// 거친다. 키 요청은 수를 세고(httpfilter.ClientKeysLimit) 응답 본문은 다 받은 뒤에 넘긴다.
func ClientMetadata(proxy netip.AddrPort) *hcmv3.HttpConnectionManager {
	return manager(route.ClientMetadata(),
		httpfilter.ClientMetadataHost(), httpfilter.ClientKeysLimit(), httpfilter.ClientMetadataProxy(proxy),
		httpfilter.ClientMetadataBody())
}

// DoH는 policy 서비스의 DNS over HTTPS 질의를 resolver와 newDomainResolver에 전달하는 DNS over HTTPS 리스너의 처리다(route.DoH). 두
// 주소는 운영자가 정한 것이고 사설 대역에 있을 수 있어, 그 대역에 연결하지 않는 프록시(Smokescreen)를 거치지 않는다. 응답 본문은 다 받은 뒤에
// 넘긴다. 받는 연결은 평문이지만 HTTP/2로 전달하는 요청의 :scheme은 resolver와의 연결을 따라 https다.
func DoH(resolver, newDomainResolver string) *hcmv3.HttpConnectionManager {
	m := manager(route.DoH(resolver, newDomainResolver), httpfilter.DoHHost(), httpfilter.DoHBody())
	m.SchemeHeaderTransformation = &corev3.SchemeHeaderTransformation{MatchUpstream: true}
	return m
}

// manager는 받은 요청을 filters를 거쳐 routes대로 전달하는 처리다. 경로와 쿼리는 정규화하지 않고 받은 글자 그대로 전달하고, 받는 쪽에 요청 ID를
// 보내지 않는다.
func manager(routes *routev3.RouteConfiguration, filters ...*hcmv3.HttpFilter) *hcmv3.HttpConnectionManager {
	return &hcmv3.HttpConnectionManager{
		StatPrefix:        routes.GetName(),
		RequestTimeout:    durationpb.New(layout.RequestTimeout),
		GenerateRequestId: wrapperspb.Bool(false),
		RouteSpecifier:    &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: routes},
		HttpFilters:       append(append([]*hcmv3.HttpFilter{accesslog.PathRecorder()}, filters...), httpfilter.Router()),
		AccessLog:         accesslog.Config(routes.GetName()),
	}
}
