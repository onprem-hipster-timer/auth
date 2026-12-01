// Package httpfilter는 envoyconfig가 리스너에 두는 HTTP 필터와, 경로가 그 필터에 주는 경로 설정이다. 필터마다 쓰는 값만 받는다.
package httpfilter

import (
	bufferv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
	routerv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 경로 설정이 이름으로 가리키는 필터.
const (
	ExtProcName = "envoy.filters.http.ext_proc"
	BufferName  = "envoy.filters.http.buffer"
)

// Buffer는 Kratos로 가는 요청 본문을 layout.KratosMaxRequestBytes까지 모두 받은 뒤에 다음 필터로 넘기는 필터다. 넘으면 413으로
// 응답한다.
func Buffer() *hcmv3.HttpFilter {
	limit := wrapperspb.UInt32(layout.KratosMaxRequestBytes)
	return typedconfig.Filter(BufferName, &bufferv3.Buffer{MaxRequestBytes: limit})
}

// BufferDisabled는 본문을 모으지 않고 흘려 넘기는 경로 설정이다.
func BufferDisabled() *anypb.Any {
	return typedconfig.Any(&bufferv3.BufferPerRoute{Override: &bufferv3.BufferPerRoute_Disabled{Disabled: true}})
}

// Router는 경로대로 전달하는 마지막 필터다. x-envoy-* 헤더를 추가하지 않는다.
func Router() *hcmv3.HttpFilter {
	return typedconfig.Filter("envoy.filters.http.router", &routerv3.Router{SuppressEnvoyHeaders: true})
}
