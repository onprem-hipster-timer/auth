package policy

import (
	"net/http"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/inspect"
)

// 성공하면 메일을 큐에 넣을 수 있는 제출 경로 (가입, 인증·복구 코드 요청, 설정 변경). 경로는 대소문자까지 같아야 한다.
var mailFlowSubmitPaths = map[string]bool{
	layout.RegistrationSubmitPath: true,
	layout.VerificationSubmitPath: true,
	layout.RecoverySubmitPath:     true,
	layout.SettingsSubmitPath:     true,
}

// MailSubmit은 성공하면 메일을 큐에 넣을 수 있는 POST인지 답한다.
func (req *Request) MailSubmit() bool {
	return req.Method == http.MethodPost && mailFlowSubmitPaths[inspect.PathOnly(req.Path)]
}

// MailSubmitAccepted는 메일 제출에 Kratos가 답한 상태(:status 값)가 메일 제출 훅을 부를 성공(200, 303)인지 답한다.
func MailSubmitAccepted(status string) bool {
	code, _ := strconv.Atoi(status)
	return code == 200 || code == 303
}
