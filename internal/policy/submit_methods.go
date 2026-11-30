package policy

import "github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"

// SubmitMethods는 제출 경로 submitPath(layout의 *SubmitPath)가 받는 method와 필드다. method와 필드는 이름 순이다.
func SubmitMethods(submitPath string) []SubmitMethod {
	return submission.Methods(submitPath)
}
