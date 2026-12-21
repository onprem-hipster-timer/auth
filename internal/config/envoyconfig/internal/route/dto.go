package route

import "time"

// Options는 공개 리스너 경로의 배포마다 다른 값이다.
type Options struct {
	// OriginHeader가 비어 있지 않으면 Kratos, Hydra, 인가 서비스로 전달하기 전에 이 헤더를 제거한다
	OriginHeader string
	// CORSOrigins가 비어 있지 않으면 이 출처의 교차 출처 요청을 허용한다(httpfilter.CORSPolicy)
	CORSOrigins []string
	// LimitAddresses가 true이면 policy 서비스가 검사하는 Kratos 경로와 설정 변경 제출 경로에 주소별 요청 제한 표시를 붙이고,
	// ClientIDMetadata도 true이면 인가 엔드포인트(layout.HydraAuthPath)에도 붙인다
	LimitAddresses bool
	// ClientIDMetadata가 true이면 토큰 엔드포인트(layout.HydraTokenPath)도 policy 서비스를 거쳐 Hydra로 전달한다
	ClientIDMetadata bool
	// ReadyTimeout은 인가 서비스가 layout.ReadyPath에서 대상을 확인하는 시간이다. 0이면 layout.DefaultReadyTimeout이다
	ReadyTimeout time.Duration
}
