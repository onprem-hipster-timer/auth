package inspect

import (
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// 소셜 로그인(method=oidc) 제출을 받는 경로. 처음 쓰는 소셜 계정이면 로그인 제출도 가입으로 이어진다.
var oidcSubmitPaths = map[string]bool{
	layout.RegistrationSubmitPath: true,
	layout.LoginSubmitPath:        true,
}

// DropOIDCEmail은 submitPath의 제출 sub가 소셜 로그인 제출이면 traits.email을 뺀다. 소셜 계정의 이메일은 제공자가 준 값만 쓴다.
func DropOIDCEmail(submitPath string, sub *submission.Submission) error {
	if !oidcSubmitPaths[submitPath] || sub == nil || sub.Method() != submission.MethodOIDC {
		return nil
	}
	return sub.DropTraitsEmail()
}
