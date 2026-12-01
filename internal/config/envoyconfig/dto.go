package envoyconfig

import (
	"time"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
)

// Settings는 배포마다 다른 Envoy 설정 값이다. RateLimit만 DefaultRateLimit인 값이면 deploy/envoy.json과 같은 설정을 만든다.
type Settings struct {
	// OriginHeader가 비어 있지 않으면 공개 리스너는 OriginHeader 헤더의 값이 OriginValue인 요청만 처리하고, 그 밖의
	// 요청에는 403으로 응답한다(layout.HealthPath 제외). Kratos와 Hydra로 전달하기 전에 이 헤더를 제거한다.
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
