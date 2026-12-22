package httpfilter

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ExtProc는 policy 서비스에 묻는 ext_proc 필터다. 요청 헤더는 항상 보내고, 나머지 단계는 policy 서비스가 요청 헤더에 답하면서 요청마다 켠다(mode_override).
// limitIdentifiers가 true이면 policy 서비스가 답에 붙인 식별자 키(layout.IdentifierLimitNamespace)를 동적 메타데이터로 받는다.
func ExtProc(limitIdentifiers bool) *hcmv3.HttpFilter {
	p := &extprocv3.ExternalProcessor{
		GrpcService: &corev3.GrpcService{
			TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
				EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{ClusterName: cluster.PolicyName},
			},
		},
		// policy 서비스에 닿지 않거나 답이 늦으면 요청을 넘기지 않는다
		FailureModeAllow: false,
		ProcessingMode: &extprocv3.ProcessingMode{
			RequestHeaderMode:   extprocv3.ProcessingMode_SEND,
			ResponseHeaderMode:  extprocv3.ProcessingMode_SKIP,
			RequestTrailerMode:  extprocv3.ProcessingMode_SKIP,
			ResponseTrailerMode: extprocv3.ProcessingMode_SKIP,
		},
		AllowModeOverride: true,
		MessageTimeout:    durationpb.New(layout.MessageTimeout),
	}
	if limitIdentifiers {
		p.MetadataOptions = &extprocv3.MetadataOptions{ReceivingNamespaces: &extprocv3.MetadataOptions_MetadataNamespaces{
			Untyped: []string{layout.IdentifierLimitNamespace},
		}}
	}
	return typedconfig.Filter(ExtProcName, p)
}

// ExtProcDisabled는 ext_proc 필터(policy 서비스나 hook-client)에 묻지 않는 경로 설정이다.
func ExtProcDisabled() *anypb.Any {
	return typedconfig.Any(&extprocv3.ExtProcPerRoute{Override: &extprocv3.ExtProcPerRoute_Disabled{Disabled: true}})
}
