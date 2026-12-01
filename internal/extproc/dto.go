package extproc

import "github.com/onprem-hipster-timer/auth/internal/policy"

// request는 ext_proc 스트림 하나가 받은 Kratos 요청이다.
type request struct {
	policy.Request
	status        string // Kratos 응답 상태
	startsCourier bool
}
