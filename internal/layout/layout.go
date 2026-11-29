// Package layout은 Envoy 설정(cmd/envoyconfig)과 policy 서비스(cmd/policy)가 함께 쓰는 주소와 경로다.
// 모든 프로세스는 한 인스턴스 안에서 localhost를 나눠 쓴다.
package layout

import (
	"slices"
	"strings"
)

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

// HydraPrefixes로 시작하는 경로와 HydraPaths와 같은 경로는 Hydra로, 그 밖의 경로는 Kratos로 간다
var (
	HydraPrefixes = []string{"/oauth2/", "/.well-known/"}
	HydraPaths    = []string{"/userinfo"}
)

// ToHydra는 :path(경로?쿼리 문자열)가 Hydra로 가는지 답한다. Envoy의 경로 규칙처럼 접두사는 :path의 앞부분과,
// 같은 경로는 쿼리 문자열을 뗀 경로와 대소문자까지 비교한다
func ToHydra(path string) bool {
	for _, prefix := range HydraPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return slices.Contains(HydraPaths, strings.SplitN(path, "?", 2)[0])
}

// Kratos 셀프서비스 제출 경로. policy 서비스는 요청 경로를 소문자·끝 슬래시 없이 바꿔 이 값과 비교한다
const (
	SettingsSubmitPath     = "/self-service/settings"
	LoginSubmitPath        = "/self-service/login"
	RegistrationSubmitPath = "/self-service/registration"
	VerificationSubmitPath = "/self-service/verification"
	RecoverySubmitPath     = "/self-service/recovery"
)
