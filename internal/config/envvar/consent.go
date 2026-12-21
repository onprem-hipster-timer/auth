package envvar

import (
	"fmt"
	"strconv"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// ConsentUIURL은 인가 서비스(cmd/policy consent)가 읽는 환경 변수다.
var ConsentUIURL = Var{
	Name: "CONSENT_UI_URL",
	Effect: "인가 화면이 필요한 클라이언트의 인가 요청에서 브라우저를 보낼 인가 화면 주소(http 또는 https). 인가 서비스가 " +
		"쿼리 문자열에 `consent_challenge`를 추가해 이 주소로 303 응답한다. 설정하지 않으면 그런 인가 요청을 `access_denied`로 거부한다. " +
		"`skip_consent` 클라이언트의 인가 요청에는 사용하지 않는다. http, https 주소가 아니면 실행되지 않는다",
}

// HealthReadyTimeout은 인가 서비스가 GET layout.ReadyPath에서 대상을 모두 확인하기까지 기다리는 시간이다(ReadyTimeout). Envoy
// 설정을 생성할 때(cmd/policy config)도 읽어 Envoy가 그 응답을 기다리는 시간을 정한다.
var HealthReadyTimeout = Var{
	Name:    "HEALTH_READY_TIMEOUT",
	Default: layout.DefaultReadyTimeout.String(),
	Effect: "`" + layout.ReadyPath + "`가 대상을 모두 확인하기까지 기다리는 시간(예: `5s`, `1500ms`). 이 시간 안에 답하지 않은 " +
		"대상은 준비되지 않은 것으로 보고 503으로 응답한다. Envoy는 이 경로의 응답을 이 시간보다 " +
		seconds(layout.ReadyResponseMargin) + " 더 기다린다. 0보다 길고 " + seconds(layout.MaxReadyTimeout) + " 이하인 기간이 " +
		"아니면 실행되지 않는다",
}

// Consent는 인가 서비스가 읽는 환경 변수 전부다.
var Consent = []Var{
	ConsentUIURL, ClientIDMetadataTrustedClients, ClientIDMetadataReadScope, ClientIDMetadataWriteScope,
	ClientIDMetadataOptInScopes, ClientIDMetadataResources, HealthReadyTimeout, KratosHookURL, ClientIDMetadataEnabled,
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
