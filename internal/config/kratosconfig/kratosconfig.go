// Package kratosconfig는 deploy/kratos/kratos.yml 뒤에 읽는 Kratos 추가 설정을 만든다. policy 이미지(cmd/policy config)가
// 시작할 때 환경 변수로 읽은 Hooks로 만들어 Kratos와 공유하는 볼륨에 쓴다. 추가 설정은 policy 서비스와 인가 서비스가 기대는
// 설정(settings)을 언제나 담는다. Kratos는 뒤에 읽은 파일의 값으로 앞 파일의 같은 키를 바꾸고 목록은 통째로 바꾸므로, kratos.yml에서
// 이 키를 바꿔도 적용되지 않는다.
package kratosconfig

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// FromEnv는 훅 환경 변수와 SECOND_FACTOR_ENABLED(envvar.Config)를 읽는다. KRATOS_HOOK_URL이 비어 있지 않으면 훅을 둔다. 주소와
// 토큰 설정의 검사는 envoyconfig.FromEnv가 한다.
func FromEnv() (Hooks, error) {
	secondFactor, err := envvar.SecondFactorEnabled.Bool()
	if err != nil {
		return Hooks{}, fmt.Errorf("%s를 읽을 수 없음: %w", envvar.SecondFactorEnabled.Name, err)
	}
	h := Hooks{
		Enabled:      strings.TrimSpace(envvar.KratosHookURL.Value()) != "",
		SchemaID:     envvar.GuestSchemaID.Value(),
		SecondFactor: secondFactor,
	}
	if h.SchemaID == DefaultSchemaID {
		return Hooks{}, fmt.Errorf("%s가 회원 identity schema id(%s)와 같음", envvar.GuestSchemaID.Name, DefaultSchemaID)
	}
	return h, nil
}

// Render는 h로 만든 Kratos 추가 설정(JSON)이다. 언제나 settings(h)를 담는다.
func Render(h Hooks) ([]byte, error) {
	config, err := settings(h)
	if err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
