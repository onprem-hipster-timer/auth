package envoyconfig

import (
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"

	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	credentialv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/credential_injector/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	oauth2v3 "github.com/envoyproxy/go-control-plane/envoy/extensions/http/injected_credentials/oauth2/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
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
	// hookSecretName은 훅 클라이언트 비밀 값의 SDS 리소스 이름이다(layout.HookClientSecretFile).
	hookSecretName = "kratos_hook_client_secret" //nolint:gosec // SDS 리소스 이름이고 비밀 값이 아니다
	// hookInjectorFilter는 Authorization 헤더를 넣는 필터의 이름이다.
	hookInjectorFilter = "envoy.filters.http.credential_injector"
	// nodeName은 훅 리스너를 둔 설정의 노드 id와 클러스터 이름이다.
	nodeName = "auth"
)

// hookManager는 kratosconfig.WebHookPaths의 POST 요청을 h.URL 뒤에 같은 경로를 붙여 전달하고 그 밖의 요청에는 404로 응답하는 훅
// 리스너의 HTTP 처리다. 전달하는 요청의 Host는 h.URL의 호스트로 바꾸고 Authorization 헤더는 hookInjector가 바꾼다. 요청 본문은 공개
// 리스너와 같은 상한을 넘으면 413으로 응답한다. h.URL은 FromEnv가 확인한 주소다.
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
		Match:  &routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: "/"}},
		Action: &routev3.Route_DirectResponse{DirectResponse: &routev3.DirectResponseAction{Status: http.StatusNotFound}},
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
			accesslog.PathRecorder(), httpfilter.RequestBodyLimit(), hookInjector(h.ClientID, h.Audience), httpfilter.Router(),
		},
		AccessLog: accesslog.Config(hookName),
	}
}

// hookInjector는 받은 Authorization 헤더를 지우고 훅 클라이언트의 액세스 토큰(Bearer)을 넣는 필터다. 토큰은 Hydra의 토큰
// 엔드포인트에서 client credentials grant(client_secret_post)로 받고, 유효 시간의 절반이 지나면 다시 받는다. 받지 못하면
// layout.HookTokenRetryInterval마다 다시 요청하고, 그동안 이전 토큰을 만료될 때까지 쓴다. 쓸 토큰이 없으면 요청을 전달하지
// 않고 401로 응답한다.
func hookInjector(clientID, audience string) *hcmv3.HttpFilter {
	hydra := "http://" + net.JoinHostPort(layout.HydraHost, strconv.Itoa(layout.HydraPort))
	token := &oauth2v3.OAuth2{
		TokenEndpoint: &corev3.HttpUri{
			Uri:              hydra + layout.HydraTokenPath,
			HttpUpstreamType: &corev3.HttpUri_Cluster{Cluster: cluster.HydraName},
			Timeout:          durationpb.New(layout.HookTokenTimeout),
		},
		FlowType: &oauth2v3.OAuth2_ClientCredentials_{ClientCredentials: &oauth2v3.OAuth2_ClientCredentials{
			ClientId: clientID,
			ClientSecret: &tlsv3.SdsSecretConfig{
				Name: hookSecretName,
				SdsConfig: &corev3.ConfigSource{
					ResourceApiVersion: corev3.ApiVersion_V3,
					ConfigSourceSpecifier: &corev3.ConfigSource_PathConfigSource{PathConfigSource: &corev3.PathConfigSource{
						Path: path.Join(layout.HookClientDir, layout.HookClientSecretFile),
					}},
				},
			},
			AuthType: oauth2v3.OAuth2_URL_ENCODED_BODY,
		}},
		TokenFetchRetryInterval: durationpb.New(layout.HookTokenRetryInterval),
		EndpointParams:          []*oauth2v3.OAuth2_EndpointParameter{{Name: "audience", Value: audience}},
	}
	return typedconfig.Filter(hookInjectorFilter, &credentialv3.CredentialInjector{
		Overwrite:                     true,
		AllowRequestWithoutCredential: false,
		Credential: &corev3.TypedExtensionConfig{
			Name: "envoy.http.injected_credentials.oauth2", TypedConfig: typedconfig.Any(token),
		},
	})
}

// hookCluster는 애플리케이션 훅 주소의 호스트로 가는 클러스터다.
func hookCluster(h *KratosHook) *clusterv3.Cluster {
	target, _ := url.Parse(h.URL)
	c := cluster.URL(hookTargetName, target)
	c.ConnectTimeout = durationpb.New(layout.KratosHookConnectTimeout)
	return c
}
