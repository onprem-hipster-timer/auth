package envoyconfig

import (
	"time"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
)

// Settings는 배포마다 다른 Envoy 설정 값이다. RateLimit만 DefaultRateLimit인 값이면 deploy/envoy.json과 같은 설정을 만든다.
type Settings struct {
	// OriginHeader가 비어 있지 않으면 공개 리스너는 OriginHeader 헤더의 값이 OriginValue인 요청만 처리하고, 그 밖의
	// 요청에는 403으로 응답한다(layout.AlivePath, layout.ReadyPath 제외). Kratos와 Hydra로 전달하기 전에 이 헤더를 제거한다.
	// OriginHeader는 소문자다
	OriginHeader, OriginValue string
	// CORSOrigins가 비어 있지 않으면 이 출처의 교차 출처 요청을 허용한다(corsPolicy). 비어 있으면 CORS 응답 헤더를 붙이지 않는다
	CORSOrigins []string
	// TrustedProxyHops는 Envoy 앞에서 X-Forwarded-For에 주소를 덧붙이는 프록시의 수다(xff_num_trusted_hops). 0이면 공개
	// 리스너는 Envoy에 연결한 쪽 주소를 클라이언트 주소로 쓴다
	TrustedProxyHops uint32
	// RateLimit이 nil이 아니면 Kratos로 가는 제출을 클라이언트 주소마다(addressLimit), 식별자 키마다(identifierLimit) 센다.
	// nil이면 세지 않는다
	RateLimit *RateLimit
	// AdminListener가 true이면 관리 리스너(adminListener)를 둔다
	AdminListener bool
	// AdminJWT가 nil이 아니면 공개 리스너에 토큰을 확인하는 관리 경로(tokenAdminRoutes)를 둔다
	AdminJWT *AdminJWT
	// KratosHook이 nil이 아니면 Kratos가 애플리케이션 훅을 보내는 훅 리스너를 둔다
	KratosHook *KratosHook
	// ClientIDMetadata가 true이면 토큰 엔드포인트도 policy 서비스를 거쳐 Hydra로 전달한다(CLIENT_ID_METADATA_ENABLED)
	ClientIDMetadata bool
	// ClientMetadataProxy는 ClientIDMetadata가 true일 때 클라이언트 정보 리스너가 문서와 키의 호스트에 연결하며 거치는 HTTP CONNECT 프록시의
	// IP 주소와 포트다(CLIENT_ID_METADATA_PROXY). ClientIDMetadata가 true이면 정해야 한다
	ClientMetadataProxy string
	// Resolver와 NewDomainResolver는 DNS over HTTPS 리스너가 질의를 전달하는 https 주소다(CLIENT_ID_METADATA_RESOLVER,
	// CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER). ClientIDMetadata가 true일 때만 쓰고, 둘 다 비어 있으면 리스너를 두지 않는다
	Resolver, NewDomainResolver string
	// ReadyTimeout은 layout.ReadyPath 요청에서 Kratos와 Hydra 각각의 응답을 기다리는 시간이다(HEALTH_READY_TIMEOUT). 0이면
	// layout.DefaultReadyTimeout이다
	ReadyTimeout time.Duration
}

// KratosHook은 훅 리스너의 값이다. 훅 리스너는 Kratos가 보낸 훅 요청을 URL 뒤에 같은 경로를 붙인 주소로 전달하고, Authorization
// 헤더를 Hydra가 ClientID 클라이언트에 발급한 액세스 토큰(aud에 Audience)으로 바꾼다.
type KratosHook struct {
	URL, Audience, ClientID string
}

// AdminJWT는 공개 리스너의 관리 경로가 요구하는 토큰의 조건이다. Authorization: Bearer 토큰의 서명을 JWKSURI의 키로 확인하고
// iss가 Issuer, aud에 Audience가 있으며 만료되지 않았고 sub가 Subjects 중 하나여야 한다.
type AdminJWT struct {
	Issuer, JWKSURI, Audience string
	Subjects                  []string
}

// RateLimit은 요청 제한 값이다. 클라이언트 주소와 메서드마다 Window 동안 PerAddress번, 식별자 키마다 PerIdentifier번까지 받는다.
type RateLimit struct {
	PerAddress, PerIdentifier int
	Window                    time.Duration
}

// AccessLogField는 접근 로그 JSON의 필드 하나다.
type AccessLogField = accesslog.Field

// hydraClient는 hook-client가 Hydra 관리 API로 등록하는 훅 클라이언트다.
type hydraClient struct {
	ID                      string   `json:"client_id"`
	Secret                  string   `json:"client_secret"`
	Name                    string   `json:"client_name"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	Audience                []string `json:"audience"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}
