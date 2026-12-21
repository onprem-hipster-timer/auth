package envoyconfig

import (
	"net/http"
	"net/url"
	"path"

	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 훅 리스너의 이름.
const (
	// hookName은 훅 리스너와 그 HTTP 통계, 경로 설정의 이름이다.
	hookName = "kratos_hook"
	// hookTargetName은 애플리케이션으로 가는 클러스터의 이름이다.
	hookTargetName = "kratos_hook_target"
)

// hookManager는 kratosconfig.WebHookPaths의 POST 요청을 h.URL 뒤에 같은 경로를 붙여 전달하고 그 밖의 요청에는 404로 응답하는 훅
// 리스너의 HTTP 처리다. 전달하는 요청의 Host는 h.URL의 호스트로 바꾸고 Authorization 헤더는 hookAuthorization이 바꾼다. 404로
// 응답하는 요청은 hook-client에 묻지 않는다. 요청 본문은 공개 리스너와 같은 상한을 넘으면 413으로 응답한다. h.URL은 FromEnv가
// 확인한 주소다.
func hookManager(h *KratosHook) *hcmv3.HttpConnectionManager {
	target, _ := url.Parse(h.URL)
	var routes []*routev3.Route
	for _, p := range kratosconfig.WebHookPaths() {
		routes = append(routes, &routev3.Route{
			Match: &routev3.RouteMatch{
				PathSpecifier: &routev3.RouteMatch_Path{Path: p},
				Headers: []*routev3.HeaderMatcher{{
					Name: ":method",
					HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: &matcherv3.StringMatcher{
						MatchPattern: &matcherv3.StringMatcher_Exact{Exact: http.MethodPost},
					}},
				}},
			},
			Action: &routev3.Route_Route{Route: &routev3.RouteAction{
				ClusterSpecifier:     &routev3.RouteAction_Cluster{Cluster: hookTargetName},
				PrefixRewrite:        path.Join(target.EscapedPath(), p),
				HostRewriteSpecifier: &routev3.RouteAction_HostRewriteLiteral{HostRewriteLiteral: target.Host},
				Timeout:              durationpb.New(layout.KratosHookResponseTimeout),
			}},
		})
	}
	routes = append(routes, &routev3.Route{
		Match: &routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: "/"}},
		Action: &routev3.Route_DirectResponse{
			DirectResponse: &routev3.DirectResponseAction{Status: http.StatusNotFound},
		},
		TypedPerFilterConfig: map[string]*anypb.Any{httpfilter.ExtProcName: httpfilter.ExtProcDisabled()},
	})
	return &hcmv3.HttpConnectionManager{
		StatPrefix:     hookName,
		NormalizePath:  wrapperspb.Bool(true),
		RequestTimeout: durationpb.New(layout.RequestTimeout),
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: &routev3.RouteConfiguration{
			Name:         hookName,
			VirtualHosts: []*routev3.VirtualHost{{Name: hookName, Domains: []string{"*"}, Routes: routes}},
		}},
		HttpFilters: []*hcmv3.HttpFilter{
			accesslog.PathRecorder(), httpfilter.RequestBodyLimit(), hookAuthorization(), httpfilter.Router(),
		},
		AccessLog: accesslog.Config(hookName),
	}
}

// hookAuthorization은 hook-client(cmd/policy hook-client)에 요청 헤더만 보내 묻는 ext_proc 필터다. hook-client는 받은
// Authorization 헤더를 훅 클라이언트의 액세스 토큰(Bearer)으로 바꾸거나, 토큰을 받지 못하면 요청을 전달하지 않고 401로 응답한다.
// hook-client에 닿지 않거나 layout.HookTokenMessageTimeout 안에 답이 없으면 요청을 전달하지 않는다. 본문은 보내지 않는다.
func hookAuthorization() *hcmv3.HttpFilter {
	return typedconfig.Filter(httpfilter.ExtProcName, &extprocv3.ExternalProcessor{
		GrpcService: &corev3.GrpcService{
			TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
				EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{ClusterName: cluster.HookClientName},
			},
		},
		FailureModeAllow: false,
		ProcessingMode: &extprocv3.ProcessingMode{
			RequestHeaderMode:   extprocv3.ProcessingMode_SEND,
			ResponseHeaderMode:  extprocv3.ProcessingMode_SKIP,
			RequestBodyMode:     extprocv3.ProcessingMode_NONE,
			ResponseBodyMode:    extprocv3.ProcessingMode_NONE,
			RequestTrailerMode:  extprocv3.ProcessingMode_SKIP,
			ResponseTrailerMode: extprocv3.ProcessingMode_SKIP,
		},
		MessageTimeout: durationpb.New(layout.HookTokenMessageTimeout),
	})
}

// hookCluster는 애플리케이션 훅 주소의 호스트로 가는 클러스터다.
func hookCluster(h *KratosHook) *clusterv3.Cluster {
	target, _ := url.Parse(h.URL)
	c := cluster.URL(hookTargetName, target)
	c.ConnectTimeout = durationpb.New(layout.KratosHookConnectTimeout)
	return c
}
