package policy

import (
	"context"
	"errors"
	"log"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/inspect"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// Content-Type 헤더의 소문자 이름과 거절 응답 본문의 미디어 타입.
const (
	contentTypeHeader = "content-type"
	jsonMediaType     = "application/json"
)

// errorResponse는 resp의 상태와 JSON 본문으로 답하는 거절 응답이다.
func errorResponse(resp Response) *Refusal {
	return &Refusal{Response: resp, Headers: []Header{{contentTypeHeader, jsonMediaType}}}
}

// 제출 검사가 답하는 응답. 필드 오류는 필드 이름과 형식 자리에 <필드 이름>, <형식>을 둔 본문이고, 답할 때는 submissionRefusal이 값을 채운다.
var (
	invalidRequestBody     = apierror.InvalidRequestBody.Response()
	invalidMethod          = apierror.InvalidMethod.Response()
	undefinedField         = apierror.UndefinedFieldTemplate()
	invalidFieldType       = apierror.InvalidFieldTypeTemplate()
	invalidIdentifier      = apierror.InvalidIdentifier.Response()
	addressNotAccepted     = apierror.AddressNotAccepted.Response()
	settingsForbidden      = apierror.SettingsRequireEmailRecovery.Response()
	guestHandleImmutable   = apierror.GuestHandleImmutable.Response()
	sessionUnavailable     = apierror.Unavailable.Response()
	guestVerifyFailed      = apierror.GuestVerificationFailed.Response()
	guestVerifyUnavailable = apierror.GuestVerificationUnavailable.Response()
)

// refuseFunc는 단계가 요청 r을 거절하면 거절 응답을, 넘기면 nil을 돌려준다.
type refuseFunc func(rules *Rules, ctx context.Context, r *request) *Refusal

// CheckSteps는 Rules.Check가 보는 순서대로 둔 단계다. Rules.Check는 처음 걸린 단계의 응답으로 답하고, 모두 지나면 본문을 넘긴다.
var CheckSteps = []CheckStep{
	bodyFormatStep,
	identifierCharsStep,
	queryStep,
	guestLoginStep,
	settingsSessionStep,
	turnstileStep,
	guestAddressStep,
	socialLoginStep,
}

// Check는 요청을 검사해 넘기지 않을 요청이면 거절 응답을, 넘길 요청이면 넘길 본문을 돌려준다. body는 본문을 읽는 요청
// (Request.ReadsBody)이면 다 받은 본문이고, 본문 없이 검사하는 요청이면 nil이다(빈 본문으로 본다). 본문을 읽는 요청은
// 읽은 제출(submission.Submission)로 다시 만든 본문을 넘긴다. Rules.LimitIdentifiers가 true이면 넘기는 식별자 제출의
// identifierKey를 limitKey로 돌려준다. 거절한 요청과 식별자가 없는 요청은 빈 값이다.
func (rules *Rules) Check(
	ctx context.Context, req *Request, body []byte,
) (refusal *Refusal, forwarded []byte, limitKey string) {
	r := newRequest(req, body)
	for _, step := range CheckSteps {
		if refusal := step.refuse(rules, ctx, r); refusal != nil {
			return refusal, nil, ""
		}
	}
	if r.submission == nil {
		return nil, body, ""
	}
	forwarded, err := r.submission.Encode()
	if err != nil {
		return errorResponse(invalidRequestBody), nil, ""
	}
	if rules.LimitIdentifiers && inspect.SubmitMethods[r.method] {
		limitKey, _ = inspect.IdentifierKey(r.method, r.submitPath, r.submission)
	}
	return nil, forwarded, limitKey
}

// submissionRefusal은 제출 본문을 읽지 못한 오류 err(submission.Read)에 답하는 응답이다.
func submissionRefusal(err error) Response {
	var unknown *submission.UnknownFieldError
	var wrong *submission.WrongTypeError
	switch {
	case errors.As(err, &unknown):
		return apierror.UndefinedField(unknown.Name).Response()
	case errors.As(err, &wrong):
		return apierror.InvalidFieldType(wrong.Name, wrong.Want).Response()
	case errors.Is(err, submission.ErrNoMethod):
		return invalidMethod
	}
	return invalidRequestBody
}

// logSubmissionRefusal은 method나 필드 때문에 거절한 제출을 로그에 남긴다. 필드 이름은 응답과 같이 apierror.FieldName으로
// 적고, 필드 값은 남기지 않는다.
func logSubmissionRefusal(r *request, err error) {
	var unknown *submission.UnknownFieldError
	var wrong *submission.WrongTypeError
	switch {
	case errors.As(err, &unknown):
		log.Printf("%s %s 제출의 method %q가 정의하지 않은 필드 %q가 있어 거절함",
			r.method, r.submitPath, unknown.Method, apierror.FieldName(unknown.Name))
	case errors.As(err, &wrong):
		log.Printf("%s %s 제출의 method %q에서 필드 %q의 형식이 달라 거절함(받는 형식: %s)",
			r.method, r.submitPath, wrong.Method, apierror.FieldName(wrong.Name), wrong.Want)
	case errors.Is(err, submission.ErrNoMethod):
		log.Printf("%s %s 제출의 method가 그 경로에 정의된 값이 아니어서 거절함", r.method, r.submitPath)
	}
}
