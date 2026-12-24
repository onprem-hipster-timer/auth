package consent

import "github.com/onprem-hipster-timer/auth/internal/consent/internal/refreshhook"

// RefreshTimeout은 리프레시 토큰 훅 요청 하나를 처리하며 Kratos를 호출하는 시간의 상한이다(refreshhook.Timeout).
const RefreshTimeout = refreshhook.Timeout
