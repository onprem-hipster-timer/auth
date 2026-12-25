// Package envoyconfig는 Envoy 부트스트랩 설정을 만든다. cmd/envoyconfig는 기본 설정(RateLimit만 DefaultRateLimit)을 deploy/envoy.json에 쓰고,
// policy 이미지(cmd/policy config)는 시작할 때 환경 변수로 읽은 Settings로 만든 설정을 Envoy와 공유하는 볼륨에 쓴다.
//
// 0.0.0.0:8080에서 받아 layout.IdentityPrefix로 시작하는 경로는 접두사를 제거한 경로로 Kratos에, layout.ToConsent인 경로는
// 경로 그대로 인가 서비스에, layout에 적은 Hydra 경로(HydraAuthPath, DiscoveryPaths, HydraTokenPath, HydraPaths)는 경로 그대로 Hydra로
// 전달한다. 그 밖의 경로에는 전달하지 않고 본문 없는 404로 응답한다. layout.AdminPrefix 하위 요청(대소문자 구분 없음)은 Kratos
// 공개 API로 전달하지 않고 404로 응답한다(토큰을 확인하는 관리 경로를 설정하면 그 경로의 요청은 제외). Kratos로 가는 요청 중
// policy 서비스가 검사하는 요청(internal/route)은 전달하기 전에 ext_proc로 policy 서비스를 호출하고, policy
// 서비스에 연결할 수 없으면 전달하지 않는다. Hydra로 가는 요청 중 layout.HydraAuthPath와 layout.DiscoveryPaths,
// Settings.ClientIDMetadata가 true이면 layout.HydraTokenPath의 요청도 같다. 그 밖의 Kratos, Hydra 요청과 인가 서비스로 가는 요청은
// policy 서비스를 호출하지 않는다.
// 공개 리스너는 경로를 고르기 전에 경로의 .과 ..을 해석하고, 퍼센트 인코딩한 비예약 문자를 풀고, 겹친 슬래시를 하나로 합친다
// (슬래시만 둘 이상인 경로는 //가 된다).
// 경로에 퍼센트 인코딩한 슬래시나 역슬래시(%2F, %5C, 대소문자 구분 없음)가 있으면 전달하지 않고 본문 없는 400으로 응답한다. 쿼리
// 문자열은 바꾸지 않는다.
// 공개 리스너는 클라이언트 주소를 Envoy에 연결한 쪽 주소나 Settings.TrustedProxyHops로 고른 X-Forwarded-For의 항목으로
// 정하고(use_remote_address, xff_num_trusted_hops), 그 밖의 헤더 처리는 Envoy의 기본 동작을 따른다: 요청을 외부 요청으로 보고
// X-Request-Id를 새 값으로 바꾸고, 받은 x-envoy-* 헤더를 지우고, X-Forwarded-For 끝에 연결한 쪽 주소를 덧붙인다.
// X-Forwarded-Proto는 TrustedProxyHops가 0이면 Envoy가 받은 연결의 스킴(http)으로 바꾸고, 0보다 크면 받은 값을 둔다(없으면
// 연결의 스킴). router는 x-envoy-* 헤더를 추가하지 않는다. 그 밖의 클라이언트 주소 헤더는 받은 그대로 전달한다.
//
// Kratos로 가는 요청은 Host를 Kratos 주소로 바꾸고, 설정 변경의 GET 이외 요청은 layout.SettingsSubmitRemovedHeaders를
// 제거한다. 연결은 3초, 응답은 15초까지 기다린다.
// 리다이렉트는 따라가지 않고 그대로 반환한다.
//
// 클라이언트 정보 리스너와 DNS over HTTPS 리스너를 뺀 모든 리스너는 모든 경로에서 요청 본문을 1 MiB(layout.MaxRequestBytes)까지 받고,
// 초과하면 413으로 응답한다. policy 서비스는 본문을 다 받은 뒤에 호출한다.
//
// 요청은 수신 시작부터 Kratos·Hydra로 전달 완료까지(policy 서비스 대기 시간 포함) 60초 안에 끝나야 하고, 초과하면 408로 응답한다.
//
// Envoy는 policy 서비스(gRPC 상태 확인), 인가 서비스, Kratos, Hydra(GET layout.AlivePath)와 훅 리스너를 두면 hook-client(gRPC
// 상태 확인), Settings.ClientIDMetadata가 true이면 Smokescreen(TCP 연결)을 주기적으로 검사하고, 경로가 layout.AlivePath인
// 요청에는 policy 서비스를 호출하지 않고 직접 응답한다(대상이 모두 정상이면 200, 아니면 503). 대상이 비정상이어도 그 대상으로
// 가는 요청은 전과 같이 전달한다(대상마다 호스트가 하나라 패닉 임계값 아래에서 모든 호스트로 보낸다).
//
// 경로가 layout.ReadyPath인 요청은 policy 서비스를 호출하지 않는다. layout.AlivePath가 503인 상태이면(alivelistener.go) Kratos와
// Hydra에 묻지 않고 503으로 응답하고, 200인 상태이면 같은 경로로 Kratos에 묻고 Kratos가 200으로 답하면 Hydra로 전달한다. 주기적으로
// 묻지 않으므로 요청이 없는 동안 Kratos와 Hydra가 이 경로 때문에 데이터베이스에 접속하지 않는다. 이 경로의 요청은
// Settings.RateLimit과 상관없이 모든 클라이언트를 합해 세고(layout.ReadyLimitBurst), 넘으면 묻지 않고 429로 응답한다.
//
// Settings.KratosHook을 정하면 layout.KratosHookListenHost:KratosHookListenPort에 훅 리스너를 둔다(hooklistener.go). Kratos가
// 보낸 훅 요청을 애플리케이션으로 전달하며 Authorization 헤더를 hook-client(layout.HookClientHost:HookClientPort)가 준 훅
// 클라이언트의 액세스 토큰으로 바꾼다.
//
// Settings.ClientIDMetadata가 true이면 layout.ClientMetadataListenHost:ClientMetadataListenPort에 클라이언트 정보 리스너를 둔다
// (outboundlistener.ClientMetadata). policy 서비스가 요청하는 Client ID Metadata Document와 Hydra가 요청하는 클라이언트 키(문서의
// jwks_uri)를 Settings.ClientMetadataProxy의 프록시를 거쳐 받아 온다. Settings.Resolver나 Settings.NewDomainResolver도 정하면
// layout.DoHListenHost:DoHListenPort에 DNS over HTTPS 리스너를 둔다(outboundlistener.DoH).
//
// 이 패키지는 Settings를 읽어 리스너, 필터 순서, 경로, 클러스터를 조립한다. 조각은 internal 아래에 있다: 필터(httpfilter),
// 경로(route), 대상(cluster), 관리 리스너와 관리 경로 토큰(adminlistener), 외부로 전달하는 리스너(outboundlistener),
// 접근 로그(accesslog), Any 감싸기(typedconfig).
package envoyconfig

import (
	"bytes"
	"cmp"
	"encoding/json"
	"net/netip"
	"time"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/adminlistener"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/outboundlistener"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/route"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ingressName은 공개 리스너와 그 HTTP 통계, 경로 설정의 이름이다.
const ingressName = "ingress"

// 문서가 쓰는 값.
const (
	// AddressLimitRequests는 Envoy가 클라이언트 주소마다 세는 요청이다.
	AddressLimitRequests = httpfilter.AddressLimitRequests
	// IdentifierLimitRequests는 Envoy가 식별자별로 세는 요청이다.
	IdentifierLimitRequests = httpfilter.IdentifierLimitRequests
)

// AccessLogFields는 Envoy가 요청마다 표준 출력에 남기는 접근 로그(JSON 한 줄)의 필드다. listener 필드는 리스너 이름이다.
var AccessLogFields = accesslog.Fields

// Render는 s로 만든 부트스트랩 설정을 들여쓴 JSON으로 반환한다.
func Render(s Settings) ([]byte, error) {
	return indent(bootstrap(s))
}

// indent는 m을 들여쓴 JSON으로 반환한다.
func indent(m proto.Message) ([]byte, error) {
	out, err := protojson.Marshal(m)
	if err != nil {
		return nil, err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, out, "", "  "); err != nil {
		return nil, err
	}
	indented.WriteByte('\n')
	return indented.Bytes(), nil
}

func bootstrap(s Settings) *bootstrapv3.Bootstrap {
	listeners := []*listenerv3.Listener{listener(s), aliveListener(s)}
	clusters := []*clusterv3.Cluster{
		cluster.Kratos(), cluster.Hydra(), cluster.Policy(), cluster.Consent(), cluster.Alive(),
	}
	if s.AdminListener {
		address := cluster.SocketAddress(layout.AdminListenHost, layout.AdminListenPort)
		listeners = append(listeners, httpListener(adminlistener.Name, address, adminlistener.Manager()))
	}
	if s.AdminListener || s.AdminJWT != nil {
		clusters = append(clusters, cluster.KratosAdmin(), cluster.HydraAdmin())
	}
	if s.AdminJWT != nil {
		clusters = append(clusters, adminlistener.JWKSCluster(s.AdminJWT.JWKSURI))
	}
	if h := s.KratosHook; h != nil {
		address := cluster.SocketAddress(layout.KratosHookListenHost, layout.KratosHookListenPort)
		listeners = append(listeners, httpListener(hookName, address, hookManager(h)))
		clusters = append(clusters, hookCluster(h), cluster.HookClient())
	}
	if s.ClientIDMetadata {
		proxy := netip.MustParseAddrPort(s.ClientMetadataProxy)
		address := cluster.SocketAddress(layout.ClientMetadataListenHost, layout.ClientMetadataListenPort)
		l := httpListener(route.ClientMetadataName, address, outboundlistener.ClientMetadata(proxy))
		listeners = append(listeners, limitBuffer(l, layout.ClientKeysMaxBytes))
		clusters = append(clusters, cluster.Smokescreen(), cluster.ClientMetadata(proxy))
		if s.Resolver != "" || s.NewDomainResolver != "" {
			address := cluster.SocketAddress(layout.DoHListenHost, layout.DoHListenPort)
			l := httpListener(cluster.DoHName, address, outboundlistener.DoH(s.Resolver, s.NewDomainResolver))
			listeners = append(listeners, limitBuffer(l, layout.DoHMaxResponseBytes))
			clusters = append(clusters, cluster.DoH())
		}
	}
	return &bootstrapv3.Bootstrap{
		BootstrapExtensions: []*corev3.TypedExtensionConfig{internalListeners()},
		StaticResources:     &bootstrapv3.Bootstrap_StaticResources{Listeners: listeners, Clusters: clusters},
	}
}

func listener(s Settings) *listenerv3.Listener {
	// policy 서비스에 묻는 ext_proc보다 앞에서 응답한다
	filters := []*hcmv3.HttpFilter{accesslog.PathRecorder(), httpfilter.Health(s.KratosHook != nil, s.ClientIDMetadata)}
	if s.OriginHeader != "" {
		filters = append(filters, httpfilter.Origin(s.OriginHeader, s.OriginValue))
	}
	if len(s.CORSOrigins) > 0 {
		// 사전 요청은 요청 제한과 policy 서비스보다 앞에서 응답한다
		filters = append(filters, httpfilter.CORS())
	}
	if j := s.AdminJWT; j != nil {
		filters = append(filters, adminlistener.TokenFilters(j.Issuer, j.JWKSURI, j.Audience)...)
	}
	filters = append(filters, httpfilter.RequestBodyLimit())
	if rl := s.RateLimit; rl != nil {
		// 본문을 다 받은 뒤, policy 서비스에 묻기 전에 센다
		filters = append(filters, httpfilter.AddressLimit(rl.PerAddress, rl.Window))
	}
	filters = append(filters, httpfilter.ExtProc(s.RateLimit != nil))
	if rl := s.RateLimit; rl != nil {
		// policy 서비스가 본문을 검사하며 붙인 식별자 키로 센다
		filters = append(filters, httpfilter.IdentifierLimit(rl.PerIdentifier, rl.Window))
	}
	timeout := readyTimeout(s)
	filters = append(filters,
		httpfilter.ReadyLimit(), httpfilter.ReadyAlive(timeout), httpfilter.ReadyKratos(timeout), httpfilter.Router())
	manager := &hcmv3.HttpConnectionManager{
		StatPrefix:    ingressName,
		NormalizePath: wrapperspb.Bool(true),
		// Hydra와 Kratos도 겹친 슬래시와 퍼센트 인코딩한 슬래시를 해석하므로 경로를 고르기 전에 표기를 하나로 맞춘다
		MergeSlashes:                 true,
		PathWithEscapedSlashesAction: hcmv3.HttpConnectionManager_REJECT_REQUEST,

		RequestTimeout: durationpb.New(layout.RequestTimeout),
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: routes(s)},
		HttpFilters:    filters,
		AccessLog:      accesslog.Config(ingressName),
		// 클라이언트 주소는 hops가 0이면 연결한 쪽 주소, N이면 X-Forwarded-For의 오른쪽에서 N번째 항목이다(예: N=1,
		// "1.1.1.1, 203.0.113.7"이면 203.0.113.7). 항목이 N개보다 적거나 그 항목이 IP가 아니면 연결한 쪽 주소다
		UseRemoteAddress:  wrapperspb.Bool(true),
		XffNumTrustedHops: s.TrustedProxyHops,
		LocalReplyConfig:  httpfilter.LocalReplies(),
	}
	return httpListener(ingressName, cluster.SocketAddress(layout.ListenHost, layout.ListenPort), manager)
}

// routes는 공개 리스너의 경로 설정이다.
func routes(s Settings) *routev3.RouteConfiguration {
	o := route.Options{
		OriginHeader: s.OriginHeader, CORSOrigins: s.CORSOrigins, LimitAddresses: s.RateLimit != nil,
		ClientIDMetadata: s.ClientIDMetadata, ReadyTimeout: readyTimeout(s),
	}
	var admin []*routev3.Route
	if s.AdminJWT != nil {
		admin = adminlistener.TokenRoutes(s.AdminJWT.Subjects)
	}
	host := route.PublicHost(o, admin)
	return &routev3.RouteConfiguration{Name: ingressName, VirtualHosts: []*routev3.VirtualHost{host}}
}

// readyTimeout은 layout.ReadyPath 요청에서 Kratos와 Hydra 각각의 응답을 기다리는 시간이다.
func readyTimeout(s Settings) time.Duration {
	return cmp.Or(s.ReadyTimeout, layout.DefaultReadyTimeout)
}

// httpListener는 address에서 받아 manager로 처리하는 리스너다.
func httpListener(name string, address *corev3.Address, manager *hcmv3.HttpConnectionManager) *listenerv3.Listener {
	return &listenerv3.Listener{
		Name:    name,
		Address: address,
		FilterChains: []*listenerv3.FilterChain{{
			Filters: []*listenerv3.Filter{{
				Name:       "envoy.filters.network.http_connection_manager",
				ConfigType: &listenerv3.Filter_TypedConfig{TypedConfig: typedconfig.Any(manager)},
			}},
		}},
	}
}

// limitBuffer는 연결 버퍼의 상한을 limit바이트로 정한 l이다.
func limitBuffer(l *listenerv3.Listener, limit uint32) *listenerv3.Listener {
	l.PerConnectionBufferLimitBytes = wrapperspb.UInt32(limit)
	return l
}
