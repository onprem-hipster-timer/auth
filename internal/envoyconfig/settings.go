package envoyconfig

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/net/http/httpguts"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// FromEnv는 Envoy 설정 환경 변수(policy.EnvVars)를 읽어 Settings를 반환한다. 값을 사용할 수 없으면 이유를 한 줄로 적은 오류를
// 반환한다. 오류에는 헤더 값을 넣지 않는다.
func FromEnv() (Settings, error) {
	var s Settings
	name := strings.ToLower(strings.TrimSpace(policy.OriginHeaderNameEnv.Value()))
	value := policy.OriginHeaderValueEnv.Value()
	switch {
	case name == "" && value == "":
	case name == "" || value == "":
		return Settings{}, fmt.Errorf("%s와 %s는 함께 설정해야 함", policy.OriginHeaderNameEnv.Name, policy.OriginHeaderValueEnv.Name)
	case !httpguts.ValidHeaderFieldName(name):
		return Settings{}, fmt.Errorf("%s가 헤더 이름이 아님: %q", policy.OriginHeaderNameEnv.Name, name)
	case !httpguts.ValidHeaderFieldValue(value) || strings.TrimSpace(value) != value:
		return Settings{}, errors.New(policy.OriginHeaderValueEnv.Name + "를 헤더 값으로 사용할 수 없음")
	default:
		s.OriginHeader, s.OriginValue = name, value
	}
	return s, nil
}
