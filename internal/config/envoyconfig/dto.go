package envoyconfig

// Settings는 배포마다 다른 Envoy 설정 값이다. 빈 값이면 deploy/envoy.json과 같은 설정을 만든다.
type Settings struct {
	// OriginHeader가 비어 있지 않으면 공개 리스너는 OriginHeader 헤더의 값이 OriginValue인 요청만 처리하고, 그 밖의
	// 요청에는 403으로 응답한다(layout.HealthPath 제외). Kratos와 Hydra로 전달하기 전에 이 헤더를 제거한다.
	// OriginHeader는 소문자다
	OriginHeader, OriginValue string
	// CORSOrigins가 비어 있지 않으면 이 출처의 교차 출처 요청을 허용한다(corsPolicy). 비어 있으면 CORS 응답 헤더를 붙이지 않는다
	CORSOrigins []string
	// AdminListener가 true이면 관리 리스너(adminListener)를 둔다
	AdminListener bool
	// AdminJWT가 nil이 아니면 공개 리스너에 토큰을 확인하는 관리 경로(tokenAdminRoutes)를 둔다
	AdminJWT *AdminJWT
	// ForwardHeaders는 layout.ClientAddressHeaders 중 Kratos로 전달하는 헤더의 소문자 이름이다(parseForwardHeaders).
	// 나머지는 Kratos로 가는 요청에서 제거한다
	ForwardHeaders map[string]bool
}

// AdminJWT는 공개 리스너의 관리 경로가 요구하는 토큰의 조건이다. Authorization: Bearer 토큰의 서명을 JWKSURI의 키로 확인하고
// iss가 Issuer, aud에 Audience가 있으며 만료되지 않았고 sub가 Subjects 중 하나여야 한다.
type AdminJWT struct {
	Issuer, JWKSURI, Audience string
	Subjects                  []string
}
