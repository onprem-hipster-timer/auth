package extproc

import "github.com/onprem-hipster-timer/auth/internal/policy"

// request는 ext_proc 스트림 하나가 받은 Kratos 요청이다.
type request struct {
	policy.Request
	status        string // Kratos 응답 상태
	startsCourier bool
	hydra         hydraResponse // 응답을 고치는 Hydra 요청의 종류
}

// discoveryField는 policy 서비스가 discovery 문서에 더하는 필드의 이름과 JSON 값이다.
type discoveryField struct {
	Name, Value string
}
