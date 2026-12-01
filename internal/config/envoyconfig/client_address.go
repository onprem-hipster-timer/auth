package envoyconfig

import (
	mutationrulesv3 "github.com/envoyproxy/go-control-plane/envoy/config/common/mutation_rules/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	headermutationv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/http/early_header_mutation/header_mutation/v3"
	customheaderv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/http/original_ip_detection/custom_header/v3"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// receivedHeaders는 Envoy가 연결한 쪽 주소를 쓰는 공개 리스너(use_remote_address)에서 받은 값을 지우거나 새로 쓰는 헤더다.
// 클라이언트 주소 헤더를 읽는 리스너에서는 Envoy가 이 헤더들의 받은 값을 그대로 두므로 먼저 지운다. x-request-id와
// X-Forwarded-Proto는 지운 뒤 Envoy가 새로 붙인다.
var receivedHeaders = []string{
	"x-request-id", "x-forwarded-proto", "x-envoy-external-address", "x-envoy-original-path", "x-envoy-original-host",
	"x-envoy-decorator-operation", "x-envoy-downstream-service-cluster", "x-envoy-downstream-service-node",
}

// clientAddress는 공개 리스너가 클라이언트 주소(%DOWNSTREAM_REMOTE_ADDRESS%)를 정하는 방법을 manager에 넣는다.
//
// header가 비어 있으면 Envoy에 연결한 쪽 주소이고 X-Forwarded-For는 바꾸지 않는다. header가 있으면 그 헤더의 첫 값이 IP 하나일
// 때 그 IP이고, 헤더가 없거나 IP 하나가 아니면(쉼표로 이은 목록, 포트가 붙은 값 등) 연결한 쪽 주소다. 이 방법은 Envoy가
// use_remote_address와 함께 쓰지 못하게 하므로, 그때 받은 값을 그대로 두는 헤더(receivedHeaders)를 먼저 지운다. header와
// 같은 이름은 지우지 않는다.
func clientAddress(manager *hcmv3.HttpConnectionManager, header string) {
	if header == "" {
		manager.UseRemoteAddress = wrapperspb.Bool(true)
		manager.SkipXffAppend = true
		return
	}
	manager.OriginalIpDetectionExtensions = []*corev3.TypedExtensionConfig{{
		Name:        "envoy.http.original_ip_detection.custom_header",
		TypedConfig: typedconfig.Any(&customheaderv3.CustomHeaderConfig{HeaderName: header}),
	}}
	var mutations []*mutationrulesv3.HeaderMutation
	for _, name := range receivedHeaders {
		if name != header {
			mutations = append(mutations, &mutationrulesv3.HeaderMutation{
				Action: &mutationrulesv3.HeaderMutation_Remove{Remove: name},
			})
		}
	}
	manager.EarlyHeaderMutationExtensions = []*corev3.TypedExtensionConfig{{
		Name:        "envoy.http.early_header_mutation.header_mutation",
		TypedConfig: typedconfig.Any(&headermutationv3.HeaderMutation{Mutations: mutations}),
	}}
}
