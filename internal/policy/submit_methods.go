package policy

import "github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"

// SubmitMethod는 제출 경로가 받는 method 하나와 그 method가 정의한 최상위 필드다.
type SubmitMethod = submission.Method

// SubmitField는 최상위 필드 하나다. Kind는 JSON 값의 형식(문자열, 불리언, 객체)이다.
type SubmitField = submission.Field

// SubmitMethods는 제출 경로 submitPath(layout의 *SubmitPath)가 받는 method와 필드다. method와 필드는 이름 순이다.
func SubmitMethods(submitPath string) []SubmitMethod {
	return submission.Methods(submitPath)
}
