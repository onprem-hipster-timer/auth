package httpfilter

import (
	"net"
	"strconv"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	extauthzv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_authz/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const (
	// ReadyLimitName은 ReadyLimit 필터의 이름이다.
	ReadyLimitName = "ready_limit"
	// ReadyAliveName은 ReadyAlive 필터의 이름이다.
	ReadyAliveName = "ready_alive"
	// ReadyKratosName은 ReadyKratos 필터의 이름이다.
	ReadyKratosName = "ready_kratos"
)

// ReadyLimit은 모든 클라이언트의 요청을 토큰 버킷 하나로 세는 local_ratelimit 필터다. 토큰은 layout.ReadyLimitBurst개까지 모아 두고
// layout.ReadyLimitInterval마다 하나씩 채운다. 토큰이 없으면 429와 다음 토큰까지 남은 초(Retry-After)로 답한다. ReadyLimitEnabled를
// 둔 경로에서만 동작한다.
func ReadyLimit() *hcmv3.HttpFilter {
	all := &corev3.RuntimeFractionalPercent{DefaultValue: &typev3.FractionalPercent{Numerator: 100}}
	f := typedconfig.Filter(ReadyLimitName, &localratelimitv3.LocalRateLimit{
		StatPrefix:             ReadyLimitName,
		FilterEnabled:          all,
		FilterEnforced:         all,
		EnableRetryAfterHeader: true,
		TokenBucket: &typev3.TokenBucket{
			MaxTokens: layout.ReadyLimitBurst, TokensPerFill: wrapperspb.UInt32(1),
			FillInterval: durationpb.New(layout.ReadyLimitInterval),
		},
	})
	f.Disabled = true
	return f
}

// ReadyLimitEnabled는 ReadyLimit 필터를 필터의 설정 그대로 거치는 경로 설정이다.
func ReadyLimitEnabled() *anypb.Any {
	return typedconfig.Any(&routev3.FilterConfig{Config: &anypb.Any{}})
}

// ReadyAlive는 cluster.Alive에 먼저 물어 layout.AlivePath가 200인 상태일 때만 다음 필터로 넘기는 ext_authz 필터다. 아니면 넘기지
// 않고 503으로 응답한다. ReadyCheckEnabled를 둔 경로에서만 동작한다.
func ReadyAlive(timeout time.Duration) *hcmv3.HttpFilter {
	return readyCheck(ReadyAliveName, cluster.AliveName, cluster.AliveName, timeout)
}

// ReadyKratos는 요청과 메서드, 경로가 같은 요청을 본문 없이 Kratos에 먼저 보내 200이면 다음 필터로 넘기는 ext_authz 필터다.
// Kratos가 5xx로 답하거나, Kratos에 연결할 수 없거나, timeout 안에 답하지 않으면 넘기지 않고 503으로 응답한다. Kratos에 보내는
// 요청에는 클라이언트의 Authorization 헤더를 넣지 않는다. ReadyCheckEnabled를 둔 경로에서만 동작한다.
func ReadyKratos(timeout time.Duration) *hcmv3.HttpFilter {
	uri := net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))
	return readyCheck(ReadyKratosName, cluster.KratosName, uri, timeout)
}

// readyCheck는 target 클러스터(주소 uri)가 200으로 답한 요청만 다음 필터로 넘기는 name이라는 ext_authz 필터다.
func readyCheck(name, target, uri string, timeout time.Duration) *hcmv3.HttpFilter {
	f := typedconfig.Filter(name, &extauthzv3.ExtAuthz{
		Services: &extauthzv3.ExtAuthz_HttpService{HttpService: &extauthzv3.HttpService{
			ServerUri: &corev3.HttpUri{
				Uri:              uri,
				HttpUpstreamType: &corev3.HttpUri_Cluster{Cluster: target},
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

// ReadyCheckEnabled는 ReadyAlive나 ReadyKratos 필터를 거치는 경로 설정이다.
func ReadyCheckEnabled() *anypb.Any {
	return typedconfig.Any(&extauthzv3.ExtAuthzPerRoute{
		Override: &extauthzv3.ExtAuthzPerRoute_CheckSettings{CheckSettings: &extauthzv3.CheckSettings{}},
	})
}
