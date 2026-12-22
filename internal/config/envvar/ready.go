package envvar

import (
	"fmt"
	"strconv"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// HealthReadyTimeout은 Envoy가 layout.ReadyPath 요청에서 Kratos와 Hydra 각각의 응답을 기다리는 시간이다(ReadyTimeout).
var HealthReadyTimeout = Var{
	Name:    "HEALTH_READY_TIMEOUT",
	Default: layout.DefaultReadyTimeout.String(),
	Effect: "`" + layout.ReadyPath + "`에서 Envoy가 Kratos와 Hydra 각각의 응답을 기다리는 시간(예: `5s`, `1500ms`). Kratos가 이 " +
		"시간 안에 답하지 않으면 503, Hydra가 답하지 않으면 504로 응답한다. 두 서비스에 차례로 묻기 때문에 요청 하나가 이 값의 두 배까지 " +
		"걸릴 수 있다. 0보다 길고 " + seconds(layout.MaxReadyTimeout) + " 이하인 기간이 아니면 실행되지 않는다",
}

// ReadyTimeout은 HealthReadyTimeout을 time.ParseDuration으로 읽는다. 없거나 비었으면 Default를 읽는다. 기간이 아니거나, 0
// 이하이거나, layout.MaxReadyTimeout보다 길면 이유를 한 줄로 적은 오류를 반환한다.
func ReadyTimeout() (time.Duration, error) {
	value := HealthReadyTimeout.Value()
	d, err := time.ParseDuration(value)
	switch {
	case err != nil:
		return 0, fmt.Errorf("%s가 기간이 아님(예: 5s, 1500ms): %q", HealthReadyTimeout.Name, value)
	case d <= 0:
		return 0, fmt.Errorf("%s는 0보다 길어야 함: %q", HealthReadyTimeout.Name, value)
	case d > layout.MaxReadyTimeout:
		return 0, fmt.Errorf("%s는 %s 이하여야 함: %q", HealthReadyTimeout.Name, layout.MaxReadyTimeout, value)
	}
	return d, nil
}

// seconds는 d를 "N초"로 적는다.
func seconds(d time.Duration) string {
	return strconv.Itoa(int(d/time.Second)) + "초"
}
