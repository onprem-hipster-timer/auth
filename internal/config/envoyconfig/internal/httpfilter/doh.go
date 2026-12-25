package httpfilter

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	dfpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/dynamic_forward_proxy/v3"
	luav3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/lua/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// DoHHostName은 DoHHost의 이름이다.
const DoHHostName = "envoy.filters.http.dynamic_forward_proxy"

// DoHHost는 경로가 정한 호스트(DoHHostRoute)의 이름을 풀어 cluster.DoH가 연결하게 하는 필터다. 풀지 못하면 503으로 응답한다.
func DoHHost() *hcmv3.HttpFilter {
	return typedconfig.Filter(DoHHostName, &dfpv3.FilterConfig{
		ImplementationSpecifier: &dfpv3.FilterConfig_DnsCacheConfig{DnsCacheConfig: cluster.DoHNames()},
	})
}

// DoHHostRoute는 요청의 Host를 host(호스트[:포트], 포트가 없으면 443)로 바꾸는 DoHHost의 경로 설정이다.
func DoHHostRoute(host string) *anypb.Any {
	return typedconfig.Any(&dfpv3.PerRouteConfig{
		HostRewriteSpecifier: &dfpv3.PerRouteConfig_HostRewriteLiteral{HostRewriteLiteral: host},
	})
}

// DoHBody는 DNS over HTTPS 응답의 본문을 다 받은 뒤에 넘기게 하는 필터다(bufferBody).
func DoHBody() *hcmv3.HttpFilter {
	return bufferBody("envoy.filters.http.lua")
}

// bufferBody는 응답 본문을 해석하지 않고 다 받은 뒤에 넘기게 하는 name 필터다. 리스너의 연결 버퍼 상한을 넘는 응답은 넘기지 않고
// 500으로 응답한다.
func bufferBody(name string) *hcmv3.HttpFilter {
	return typedconfig.Filter(name, &luav3.Lua{DefaultSourceCode: &corev3.DataSource{
		Specifier: &corev3.DataSource_InlineString{InlineString: "function envoy_on_response(handle) handle:body() end"},
	}})
}
