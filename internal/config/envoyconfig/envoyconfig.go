// Package envoyconfig는 Envoy 부트스트랩 설정을 만든다. cmd/envoyconfig는 기본 설정(Settings{})을 deploy/envoy.json에 쓰고,
// policy 이미지(cmd/policy config)는 시작할 때 환경 변수로 읽은 Settings로 만든 설정을 Envoy와 공유하는 볼륨에 쓴다.
//
// 0.0.0.0:8080에서 받아 layout.IdentityPrefix로 시작하는 경로는 접두사를 제거한 경로로 Kratos에, layout.ToConsent인 경로는
// 경로 그대로 승인 서비스에, 그 밖은 경로 그대로 Hydra로 전달한다. layout.AdminPrefix 하위 요청(대소문자 구분 없음)은 Kratos
// 공개 API로 전달하지 않고 404로 응답한다(토큰을 확인하는 관리 경로를 설정하면 그 경로의 요청은 제외). Kratos로 가는 요청 중
// policy 서비스가 검사하는 요청(kratosUncheckedRoute 밖의 요청)은 전달하기 전에 ext_proc로 policy 서비스를 호출하고, policy
// 서비스에 연결할 수 없으면 전달하지 않는다. 그 밖의 Kratos 요청과 Hydra, 승인 서비스로 가는 요청은 policy 서비스를 호출하지 않는다.
// 공개 리스너는 클라이언트 주소를 Envoy에 연결한 쪽 주소나 Settings.ClientIPHeader 헤더의 값으로 정한다(clientAddress).
// 요청을 모두 외부 요청으로 보고 X-Forwarded-Proto를 Envoy가 받은 연결의 스킴(http)으로,
// X-Request-Id를 새 값으로 바꾸며, 받은 x-envoy-* 헤더를 지운다. router는 x-envoy-* 헤더를 추가하지 않는다. 모든 요청에서
// layout.ClientAddressHeaders를 제거하고 layout.ClientAddressHeader에 클라이언트 주소를 넣는다.
//
// Kratos로 가는 요청은 Host를 Kratos 주소로 바꾸고, 설정 변경의 GET 이외 요청은 layout.SettingsSubmitRemovedHeaders를
// 제거한다. 연결은 3초, 응답은 15초까지 기다린다.
// 리다이렉트는 따라가지 않고 그대로 반환한다. Kratos로 가는 요청은 본문을 1 MiB까지 모두 받은 뒤에 policy 서비스를 호출하고,
// 초과하면 413으로 응답한다.
//
// 요청은 수신 시작부터 Kratos·Hydra로 전달 완료까지(policy 서비스 대기 시간 포함) 60초 안에 끝나야 하고, 초과하면 408로 응답한다.
//
// Envoy는 policy 서비스(gRPC 상태 확인), 승인 서비스, Kratos, Hydra(GET layout.UpstreamHealthPath)를 검사하고, :path가
// layout.HealthPath인 요청에는 policy 서비스를 호출하지 않고 직접 응답한다(네 대상이 모두 정상이면 200, 아니면 503). 대상이 비정상이어도 그 대상으로
// 가는 요청은 전과 같이 전달한다(대상마다 호스트가 하나라 패닉 임계값 아래에서 모든 호스트로 보낸다).
//
// Settings의 선택 기능: 헤더 값 확인(origin.go), CORS(cors.go), 관리 리스너와 토큰을 확인하는 관리 경로(admin.go).
package envoyconfig

import (
	"bytes"
	"encoding/json"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	bufferv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
	corsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/cors/v3"
	routerv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const (
	bufferFilter = "envoy.filters.http.buffer"
	pathHeader   = ":path"
	// 리스너와 그 HTTP 통계, 경로 설정의 이름.
	ingressName = "ingress"
	// 클러스터 이름.
	kratosName  = "kratos"
	hydraName   = "hydra"
	policyName  = "policy"
	consentName = "consent"
)

// Render는 s로 만든 부트스트랩 설정을 들여쓴 JSON으로 반환한다.
func Render(s Settings) ([]byte, error) {
	out, err := protojson.Marshal(bootstrap(s))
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
	listeners := []*listenerv3.Listener{listener(s)}
	clusters := []*clusterv3.Cluster{kratosCluster(), hydraCluster(), policyCluster(), consentCluster()}
	if s.AdminListener {
		listeners = append(listeners, adminListener())
	}
	if s.AdminListener || s.AdminJWT != nil {
		clusters = append(clusters, kratosAdminCluster())
	}
	if s.AdminJWT != nil {
		clusters = append(clusters, jwksCluster(s.AdminJWT.JWKSURI))
	}
	return &bootstrapv3.Bootstrap{
		StaticResources: &bootstrapv3.Bootstrap_StaticResources{Listeners: listeners, Clusters: clusters},
	}
}

func listener(s Settings) *listenerv3.Listener {
	// policy 서비스에 묻는 ext_proc보다 앞에서 응답한다
	filters := []*hcmv3.HttpFilter{
		pathRecorder(), {Name: "envoy.filters.http.health_check", ConfigType: typed(healthEndpoint())},
	}
	if s.OriginHeader != "" {
		filters = append(filters, originFilter(s.OriginHeader, s.OriginValue))
	}
	if len(s.CORSOrigins) > 0 {
		// 사전 요청은 요청 제한과 policy 서비스보다 앞에서 응답한다
		filters = append(filters, &hcmv3.HttpFilter{Name: corsFilter, ConfigType: typed(&corsv3.Cors{})})
	}
	if s.AdminJWT != nil {
		filters = append(filters, tokenFilters(s.AdminJWT)...)
	}
	filters = append(filters,
		&hcmv3.HttpFilter{Name: bufferFilter, ConfigType: typed(&bufferv3.Buffer{
			MaxRequestBytes: wrapperspb.UInt32(layout.KratosMaxRequestBytes),
		})},
	)
	if s.RateLimit != nil {
		// 본문을 다 받은 뒤, policy 서비스에 묻기 전에 센다
		filters = append(filters, addressLimit(s.RateLimit))
	}
	filters = append(filters, &hcmv3.HttpFilter{Name: extProcFilter, ConfigType: typed(extProc(s.RateLimit != nil))})
	if s.RateLimit != nil {
		// policy 서비스가 본문을 검사하며 붙인 식별자 키로 센다
		filters = append(filters, identifierLimit(s.RateLimit))
	}
	filters = append(filters,
		&hcmv3.HttpFilter{Name: "envoy.filters.http.router", ConfigType: typed(&routerv3.Router{SuppressEnvoyHeaders: true})},
	)
	manager := &hcmv3.HttpConnectionManager{
		StatPrefix:     ingressName,
		NormalizePath:  wrapperspb.Bool(true),
		RequestTimeout: durationpb.New(layout.RequestTimeout),
		RouteSpecifier: &hcmv3.HttpConnectionManager_RouteConfig{RouteConfig: routes(s)},
		HttpFilters:    filters,
		AccessLog:      accessLog(ingressName),
	}
	clientAddress(manager, s.ClientIPHeader)
	if s.RateLimit != nil {
		manager.LocalReplyConfig = rateLimitedReply()
	}
	return httpListener(ingressName, socketAddress(layout.ListenHost, layout.ListenPort), manager)
}

// httpListener는 address에서 받아 manager로 처리하는 리스너다.
func httpListener(name string, address *corev3.Address, manager *hcmv3.HttpConnectionManager) *listenerv3.Listener {
	return &listenerv3.Listener{
		Name:    name,
		Address: address,
		FilterChains: []*listenerv3.FilterChain{{
			Filters: []*listenerv3.Filter{{
				Name:       "envoy.filters.network.http_connection_manager",
				ConfigType: &listenerv3.Filter_TypedConfig{TypedConfig: mustAny(manager)},
			}},
		}},
	}
}
