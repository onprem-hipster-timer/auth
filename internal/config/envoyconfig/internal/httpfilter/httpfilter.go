// Package httpfilter는 envoyconfig가 리스너에 두는 HTTP 필터와, 경로가 그 필터에 주는 경로 설정이다. 필터마다 쓰는 값만 받는다.
package httpfilter

import (
	bufferv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
	routerv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ExtProcName은 경로 설정이 이름으로 가리키는 필터다.
const ExtProcName = "envoy.filters.http.ext_proc"

// BufferName은 RequestBodyLimit 필터의 이름이다.
const BufferName = "envoy.filters.http.buffer"

// RequestBodyLimit는 요청 본문의 크기 상한(layout.MaxRequestBytes)이다. 모든 리스너가 모든 경로에 둔다. Envoy의 buffer 필터로
// 본문을 상한까지 받은 뒤 다음 필터로 넘기고, 넘으면 413으로 응답한다. 본문이 없는 요청은 기다리지 않고 넘기고, 응답 본문은
// 모으지 않는다. policy 서비스에 본문을 보내는 것은 ext_proc가 요청마다 따로 정한다(ExtProc).
func RequestBodyLimit() *hcmv3.HttpFilter {
	limit := wrapperspb.UInt32(layout.MaxRequestBytes)
	return typedconfig.Filter(BufferName, &bufferv3.Buffer{MaxRequestBytes: limit})
}

// Router는 경로대로 전달하는 마지막 필터다. x-envoy-* 헤더를 추가하지 않는다.
func Router() *hcmv3.HttpFilter {
	return typedconfig.Filter("envoy.filters.http.router", &routerv3.Router{SuppressEnvoyHeaders: true})
}
