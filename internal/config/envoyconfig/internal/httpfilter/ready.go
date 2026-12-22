package httpfilter

import (
	"net"
	"strconv"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extauthzv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_authz/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ReadyKratosName은 ReadyKratos 필터의 이름이다.
const ReadyKratosName = "ready_kratos"

// ReadyKratos는 요청과 메서드, 경로가 같은 요청을 본문 없이 Kratos에 먼저 보내 200이면 다음 필터로 넘기는 ext_authz 필터다.
// Kratos가 5xx로 답하거나, Kratos에 연결할 수 없거나, timeout 안에 답하지 않으면 넘기지 않고 503으로 응답한다. Kratos에 보내는
// 요청에는 클라이언트의 Authorization 헤더를 넣지 않는다. ReadyKratosEnabled를 둔 경로에서만 동작한다.
func ReadyKratos(timeout time.Duration) *hcmv3.HttpFilter {
	f := typedconfig.Filter(ReadyKratosName, &extauthzv3.ExtAuthz{
		Services: &extauthzv3.ExtAuthz_HttpService{HttpService: &extauthzv3.HttpService{
			ServerUri: &corev3.HttpUri{
				Uri:              "http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort)),
				HttpUpstreamType: &corev3.HttpUri_Cluster{Cluster: cluster.KratosName},
				Timeout:          durationpb.New(timeout),
			},
		}},
		StatusOnError: &typev3.HttpStatus{Code: typev3.StatusCode_ServiceUnavailable},
		DisallowedHeaders: &matcherv3.ListStringMatcher{Patterns: []*matcherv3.StringMatcher{{
			MatchPattern: &matcherv3.StringMatcher_Exact{Exact: "authorization"},
		}}},
	})
	f.Disabled = true
	return f
}

// ReadyKratosEnabled는 ReadyKratos 필터를 거치는 경로 설정이다.
func ReadyKratosEnabled() *anypb.Any {
	return typedconfig.Any(&extauthzv3.ExtAuthzPerRoute{
		Override: &extauthzv3.ExtAuthzPerRoute_CheckSettings{CheckSettings: &extauthzv3.CheckSettings{}},
	})
}
