// Package layout은 Envoy 설정(cmd/envoyconfig)과 policy 서비스(cmd/policy), 문서의 값 표(cmd/docgen)가 함께 쓰는 주소·경로와
// Envoy의 시간·본문 상한이다. 모든 프로세스는 한 인스턴스 안에서 localhost를 나눠 쓴다.
package layout

import (
	"strings"
	"time"
)

// 프로세스마다 받는 주소와 포트.
const (
	// ListenHost와 ListenPort는 Envoy가 받는 주소다.
	ListenHost = "0.0.0.0"
	ListenPort = 8080

	// PolicyHost와 PolicyPort는 Envoy가 ext_proc로 묻는 policy 서비스(gRPC)의 주소다.
	PolicyHost = "127.0.0.1"
	PolicyPort = 9000

	// KratosHost, KratosPort, HydraHost, HydraPort는 프록시 대상의 주소다.
	KratosHost = "127.0.0.1"
	KratosPort = 4433
	HydraHost  = "127.0.0.1"
	HydraPort  = 4444
)

// IdentityPrefix로 시작하는 경로는 접두사를 뗀 경로(앞의 /는 남긴다)로 Kratos에, 그 밖의 경로는 그대로 Hydra로 간다.
// Envoy가 정규화한 경로를 대소문자까지 같게 비교한다.
const IdentityPrefix = "/identity/"

// KratosPath는 :path(경로?쿼리 문자열)가 IdentityPrefix로 시작하면 접두사를 뗀 Kratos 쪽 :path를 돌려준다.
func KratosPath(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, IdentityPrefix)
	if !ok {
		return "", false
	}
	return "/" + rest, true
}

// Kratos 셀프서비스 제출 경로. policy 서비스는 요청 경로를 소문자·끝 슬래시 없이 바꿔 이 값과 비교한다.
const (
	SettingsSubmitPath     = "/self-service/settings"
	LoginSubmitPath        = "/self-service/login"
	RegistrationSubmitPath = "/self-service/registration"
	VerificationSubmitPath = "/self-service/verification"
	RecoverySubmitPath     = "/self-service/recovery"
)

// Envoy가 Kratos로 가는 요청에서 제거하는 헤더. SettingsSubmitRemovedHeaders는 설정 변경의 GET 이외 요청에서 추가로
// 제거한다(설정 변경은 policy 서비스가 검사한 X-Session-Token의 세션으로만 처리된다). X-Turnstile-Token은 policy 서비스가
// 확인한 뒤 Envoy가 제거한다.
var (
	KratosRemovedHeaders         = []string{"cookie", "x-turnstile-token"}
	SettingsSubmitRemovedHeaders = []string{"authorization"}
)

// MessageTimeout은 Envoy가 policy 서비스의 한 메시지 답을 기다리는 시간이다. policy 서비스가 한 메시지에 답하기까지 걸리는 가장 긴 시간보다 길게 둔다:
// 게스트 세션의 설정 제출은 whoami(연결 3초 + 응답 15초) 다음에 Turnstile 확인(연결 3초 + 응답 5초)을 한다.
// 응답 단계의 메일 제출 훅 요청은 최대 10초다.
const MessageTimeout = 27 * time.Second

// Envoy가 Kratos에 연결하는 시간과 응답을 기다리는 시간.
const (
	KratosConnectTimeout  = 3 * time.Second
	KratosResponseTimeout = 15 * time.Second
)

// KratosMaxRequestBytes는 Kratos로 가는 요청 본문의 상한이다. policy 서비스가 본문을 모아 받는 Envoy 버퍼 한도(연결마다 1 MiB)와 같다.
// 본문을 policy 서비스에 묻기 전에 다 받아 두므로, policy 서비스가 요청 헤더에 답하기 전에 한도를 넘는 본문이 와도 413으로 끝난다.
const KratosMaxRequestBytes = 1 << 20

// RequestTimeout은 Envoy가 요청을 다 받아 넘기기까지 기다리는 시간이다: policy 서비스의 한 메시지(MessageTimeout)에 본문을 보내는 시간의 여유를 더한다.
const RequestTimeout = 60 * time.Second

// HealthPath는 Envoy가 policy 서비스, Kratos, Hydra로 전달하지 않고 직접 응답하는 상태 확인 경로다. 세 대상이 모두 정상이면
// 200, 하나라도 비정상이면 503으로 응답한다. 쿼리 문자열이 붙은 경로는 다른 경로처럼 Hydra로 전달한다.
const HealthPath = "/healthz"

// UpstreamHealthPath는 Envoy가 Kratos와 Hydra의 상태를 검사하는 GET 경로다.
const UpstreamHealthPath = "/health/ready"

// Envoy가 policy 서비스(gRPC 상태 확인 프로토콜), Kratos와 Hydra(GET UpstreamHealthPath)를 검사하는 간격, 응답 제한 시간,
// 비정상과 정상으로 바꾸는 연속 실패·성공 횟수.
const (
	HealthCheckInterval    = 2 * time.Second
	HealthCheckTimeout     = 1 * time.Second
	HealthCheckUnhealthyAt = 2
	HealthCheckHealthyAt   = 2
)
