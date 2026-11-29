// Package layout은 Envoy 설정(cmd/envoyconfig)과 policy 서비스(cmd/policy)가 함께 쓰는 주소와 경로다.
// 모든 프로세스는 한 인스턴스 안에서 localhost를 나눠 쓴다.
package layout

import "strings"

const (
	// Envoy가 받는 주소
	ListenHost = "0.0.0.0"
	ListenPort = 8080

	// Envoy가 ext_proc로 묻는 policy 서비스(gRPC)
	PolicyHost = "127.0.0.1"
	PolicyPort = 9000

	// 프록시 대상
	KratosHost = "127.0.0.1"
	KratosPort = 4433
	HydraHost  = "127.0.0.1"
	HydraPort  = 4444
)

// IdentityPrefix로 시작하는 경로는 접두사를 뗀 경로(앞의 /는 남긴다)로 Kratos에, 그 밖의 경로는 그대로 Hydra로 간다.
// Envoy가 정규화한 경로를 대소문자까지 같게 비교한다
const IdentityPrefix = "/identity/"

// KratosPath는 :path(경로?쿼리 문자열)가 IdentityPrefix로 시작하면 접두사를 뗀 Kratos 쪽 :path를 돌려준다
func KratosPath(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, IdentityPrefix)
	if !ok {
		return "", false
	}
	return "/" + rest, true
}

// Kratos 셀프서비스 제출 경로. policy 서비스는 요청 경로를 소문자·끝 슬래시 없이 바꿔 이 값과 비교한다
const (
	SettingsSubmitPath     = "/self-service/settings"
	LoginSubmitPath        = "/self-service/login"
	RegistrationSubmitPath = "/self-service/registration"
	VerificationSubmitPath = "/self-service/verification"
	RecoverySubmitPath     = "/self-service/recovery"
)
