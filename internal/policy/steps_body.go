package policy

import (
	"context"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/policy/internal/inspect"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// bodyFormatStep은 제출 본문을 method의 제출 본문 타입으로 읽는 단계다.
var bodyFormatStep = CheckStep{
	Name: "본문 형식",
	Requests: "셀프서비스 제출 경로의 GET 이외 요청. 본문을 method가 정의한 필드와 값 형식으로 읽는다. " +
		"JSON 객체나 폼으로 해석할 수 없거나 대소문자만 다른 키가 중복되면 invalid_request_body, " +
		"method가 그 경로에 정의된 값이 아니면 invalid_method, method가 정의하지 않은 필드가 있으면 undefined_field, " +
		"값의 형식이 정의와 다르면 invalid_field_type으로 응답한다" +
		"(설정 변경에서 method가 정의된 값이 아니면 설정 변경 세션 단계가 거부한다). " +
		"통과한 본문은 정의된 필드 이름으로 다시 만들어 전달한다",
	Responses: []Response{invalidRequestBody, invalidMethod, undefinedField, invalidFieldType},
	refuse: func(_ *Rules, _ context.Context, r *request) *Refusal {
		if !r.readsBody() {
			return nil
		}
		sub, err := submission.Read(r.submitPath, r.contentType, r.body)
		if err != nil {
			logSubmissionRefusal(r, err)
			return errorResponse(submissionRefusal(err))
		}
		r.submission = sub
		return nil
	},
}

// identifierCharsStep은 식별자의 문자를 보는 단계다.
var identifierCharsStep = CheckStep{
	Name:      "식별자 문자",
	Requests:  "로그인, 회원 가입, 이메일 인증, 계정 복구의 GET 이외 요청. 식별자에 ASCII가 아닌 문자가 있으면 거부한다",
	Responses: []Response{invalidIdentifier},
	refuse: func(_ *Rules, _ context.Context, r *request) *Refusal {
		if r.readsBody() && inspect.IdentifierRefused(r.submitPath, r.submission) {
			return errorResponse(invalidIdentifier)
		}
		return nil
	},
}

// queryStep은 제출 경로의 쿼리 문자열을 보는 단계다.
var queryStep = CheckStep{
	Name:      "쿼리 문자열",
	Requests:  "셀프서비스 제출 경로의 모든 요청. 쿼리 문자열에 flow 이외의 키가 있으면 거부한다(이메일 인증의 GET 요청은 code도 허용)",
	Responses: []Response{invalidRequestBody},
	refuse: func(_ *Rules, _ context.Context, r *request) *Refusal {
		if inspect.QueryRefused(r.method, r.path) {
			return errorResponse(invalidRequestBody)
		}
		return nil
	},
}

// socialLoginStep은 소셜 로그인 제출에서 traits.email을 빼는 단계다.
var socialLoginStep = CheckStep{
	Name:     "소셜 로그인",
	Requests: "회원 가입, 로그인의 GET 이외 요청. method가 oidc이면 traits.email을 제거하고 전달한다",
	refuse: func(_ *Rules, _ context.Context, r *request) *Refusal {
		if r.method == http.MethodGet {
			return nil
		}
		if err := inspect.DropOIDCEmail(r.submitPath, r.submission); err != nil {
			return errorResponse(invalidRequestBody)
		}
		return nil
	},
}
