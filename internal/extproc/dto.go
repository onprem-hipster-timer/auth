package extproc

import "github.com/onprem-hipster-timer/auth/internal/policy"

// request는 ext_proc 스트림 하나가 받은 Kratos 요청이다.
type request struct {
	policy.Request
	setCookies    []string // 접근 기록을 남길 요청의 Kratos 응답 Set-Cookie 값
	accessEvent   string   // Kratos가 답하면 남길 접근 기록의 이벤트 (없으면 빈 값)
	status        string   // Kratos 응답 상태
	startsCourier bool
}
