package policy

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// Response는 Kratos로 넘기지 않고 바로 답하는 응답의 상태와 JSON 본문이다. 값은 internal/apierror의 목록에서 만든다.
type Response = apierror.Response

// Refusal은 거절한 요청에 바로 답하는 응답이다. Headers는 응답에 그 순서대로 설정하는 헤더다.
type Refusal struct {
	Response
	Headers []Header
}

// Header는 응답 헤더 하나의 소문자 이름과 값이다.
type Header struct {
	Name, Value string
}

// Content-Type 헤더의 소문자 이름과 거절 응답 본문의 미디어 타입.
const (
	contentTypeHeader = "content-type"
	jsonMediaType     = "application/json"
)

// errorResponse는 resp의 상태와 JSON 본문으로 답하는 거절 응답이다.
func errorResponse(resp Response) *Refusal {
	return &Refusal{Response: resp, Headers: []Header{{contentTypeHeader, jsonMediaType}}}
}

// 제출 검사가 답하는 응답. 요청 한도는 retry_after 값 자리에 %d를 둔 본문이고, 답할 때는 apierror.RateLimited로 값을 채운다.
// 필드 오류는 필드 이름과 형식 자리에 <필드 이름>, <형식>을 둔 본문이고, 답할 때는 submissionRefusal이 값을 채운다.
var (
	tooManyRequests        = apierror.RateLimited.Template()
	invalidRequestBody     = apierror.InvalidRequestBody.Response()
	invalidMethod          = apierror.InvalidMethod.Response()
	undefinedField         = apierror.UndefinedFieldTemplate()
	invalidFieldType       = apierror.InvalidFieldTypeTemplate()
	invalidIdentifier      = apierror.InvalidIdentifier.Response()
	addressNotAccepted     = apierror.AddressNotAccepted.Response()
	settingsForbidden      = apierror.SettingsRequireEmailRecovery.Response()
	guestHandleImmutable   = apierror.GuestHandleImmutable.Response()
	sessionUnavailable     = apierror.Unavailable.Response()
	limitStoreUnavailable  = apierror.Unavailable.Response()
	guestVerifyFailed      = apierror.GuestVerificationFailed.Response()
	guestVerifyUnavailable = apierror.GuestVerificationUnavailable.Response()
)

// CheckStep은 제출 검사(Rules.Check)의 한 단계다. Requests는 단계가 보는 요청과 하는 일, Responses는 거절할 때 답하는 응답,
// Setting은 단계를 켜고 끄는 환경 변수다(nil이면 늘 본다).
type CheckStep struct {
	Name      string
	Requests  string
	Responses []Response
	Setting   *envvar.Var
	refuse    func(rules *Rules, ctx context.Context, r *request) *Refusal
}

// CheckSteps는 Rules.Check가 보는 순서대로 둔 단계다. Rules.Check는 처음 걸린 단계의 응답으로 답하고, 모두 지나면 본문을 넘긴다.
var CheckSteps = []CheckStep{
	{
		Name: "IP별 요청 제한",
		Requests: "`" + layout.IdentityPrefix + "` 하위 요청 중 셀프서비스 제출 경로의 GET 요청과, " +
			"설정 변경을 제외한 POST·PUT·PATCH·DELETE 요청. 메서드와 클라이언트 IP 단위로 집계한다. " +
			"이 단계를 통과한 요청만 집계하며, 이후 단계에서 거부된 요청도 집계에 포함된다",
		Responses: []Response{tooManyRequests},
		Setting:   &envvar.RateLimitEnabled,
		refuse: func(rules *Rules, ctx context.Context, r *request) *Refusal {
			if rules.Counter == nil || !counted(r) {
				return nil
			}
			return rules.limitRefusal(ctx, r.method+" "+r.clientIP, rules.Limits.PerIP)
		},
	},
	{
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
	},
	{
		Name:      "식별자 문자",
		Requests:  "로그인, 회원 가입, 이메일 인증, 계정 복구의 GET 이외 요청. 식별자에 ASCII가 아닌 문자가 있으면 거부한다",
		Responses: []Response{invalidIdentifier},
		refuse: func(_ *Rules, _ context.Context, r *request) *Refusal {
			if r.readsBody() && identifierRefused(r.submitPath, r.submission) {
				return errorResponse(invalidIdentifier)
			}
			return nil
		},
	},
	{
		Name: "식별자별 요청 제한",
		Requests: "로그인, 회원 가입, 이메일 인증, 계정 복구의 POST·PUT·PATCH·DELETE 요청. " +
			"메서드, 클라이언트 IP, 제출 경로, 식별자(앞뒤 공백을 제거하고 소문자로 변환한 값) 단위로 집계한다. " +
			"이 단계를 통과한 요청만 집계하며, 이후 단계에서 거부된 요청도 집계에 포함된다",
		Responses: []Response{tooManyRequests},
		Setting:   &envvar.RateLimitEnabled,
		refuse: func(rules *Rules, ctx context.Context, r *request) *Refusal {
			if rules.Counter == nil || !submitMethods[r.method] {
				return nil
			}
			if key, ok := identifierKey(r); ok {
				return rules.limitRefusal(ctx, key, rules.Limits.PerIdentifier)
			}
			return nil
		},
	},
	{
		Name:      "쿼리 문자열",
		Requests:  "셀프서비스 제출 경로의 모든 요청. 쿼리 문자열에 flow 이외의 키가 있으면 거부한다(이메일 인증의 GET 요청은 code도 허용)",
		Responses: []Response{invalidRequestBody},
		refuse: func(_ *Rules, _ context.Context, r *request) *Refusal {
			if queryRefused(r.method, r.path) {
				return errorResponse(invalidRequestBody)
			}
			return nil
		},
	},
	{
		Name: "게스트 로그인",
		Requests: "로그인의 GET 이외 요청. 식별자가 두 개 이상이면 거부한다. " +
			"식별자가 @" + guestHandleDomain + " 주소이면 게스트 요청으로 분류한다",
		Responses: []Response{invalidRequestBody},
		Setting:   &envvar.GuestEnabled,
		refuse: func(rules *Rules, _ context.Context, r *request) *Refusal {
			return rules.guestLoginRefusal(r)
		},
	},
	{
		Name: "설정 변경 세션",
		Requests: "설정 변경의 GET 이외 요청. X-Session-Token이나 Cookie의 세션을 Kratos whoami로 조회한다. " +
			"복구 코드로 생성된 세션의 비밀번호 변경과, 게스트 기능이 활성화된 경우 게스트 세션의 profile 변경만 허용한다. " +
			"게스트 세션의 profile 변경은 traits.handle이 세션의 handle과 같을 때만 허용하고, 다르면 guest_handle_immutable로 응답한다. " +
			"게스트 세션의 요청은 게스트 요청으로 분류한다. Kratos에 연결할 수 없거나 제한 시간 안에 응답이 없는 경우에도 거부한다",
		Responses: []Response{settingsForbidden, guestHandleImmutable, sessionUnavailable},
		refuse: func(rules *Rules, ctx context.Context, r *request) *Refusal {
			if !r.settingsSubmit() {
				return nil
			}
			refusal, identityID, guest := rules.settingsRefusal(ctx, r)
			r.identityID, r.guest = identityID, guest
			return refusal
		},
	},
	{
		Name: "설정 변경 요청 제한",
		Requests: "앞 단계를 통과한 설정 변경의 POST·PUT·PATCH·DELETE 요청. " +
			"메서드와 세션의 identity(identity id가 없으면 클라이언트 IP) 단위로 집계한다. " +
			"이 단계를 통과한 요청만 집계하며, 이후 단계에서 거부된 요청도 집계에 포함된다",
		Responses: []Response{tooManyRequests},
		Setting:   &envvar.RateLimitEnabled,
		refuse: func(rules *Rules, ctx context.Context, r *request) *Refusal {
			if rules.Counter == nil || !r.settingsSubmit() || !submitMethods[r.method] {
				return nil
			}
			key := r.method + " settings ip " + r.clientIP
			if r.identityID != "" {
				key = r.method + " settings identity " + r.identityID
			}
			return rules.limitRefusal(ctx, key, rules.Limits.PerIdentity)
		},
	},
	{
		Name: "Turnstile",
		Requests: "앞 단계에서 게스트 요청으로 분류된 로그인, 설정 변경 요청. X-Turnstile-Token이 없거나, 최대 길이를 초과하거나, " +
			"검증에 실패하거나, 이미 사용된 토큰이면 guest_verification_failed로 응답한다. " +
			"Turnstile에 연결할 수 없거나 응답을 해석할 수 없으면 guest_verification_unavailable로 응답한다",
		Responses: []Response{guestVerifyFailed, guestVerifyUnavailable},
		Setting:   &envvar.GuestEnabled,
		refuse: func(rules *Rules, ctx context.Context, r *request) *Refusal {
			return rules.turnstileRefusal(ctx, r)
		},
	},
	{
		Name:      "게스트 주소",
		Requests:  "이메일 인증, 계정 복구의 GET 이외 요청. email이 @" + guestHandleDomain + " 주소이면 거부한다(게스트 기능 비활성화 시에도 적용)",
		Responses: []Response{addressNotAccepted},
		refuse: func(_ *Rules, _ context.Context, r *request) *Refusal {
			if guestAddressRefused(r) {
				return errorResponse(addressNotAccepted)
			}
			return nil
		},
	},
	{
		Name:     "소셜 로그인",
		Requests: "회원 가입, 로그인의 GET 이외 요청. method가 oidc이면 traits.email을 제거하고 전달한다",
		refuse: func(_ *Rules, _ context.Context, r *request) *Refusal {
			if r.method == http.MethodGet {
				return nil
			}
			if err := dropOIDCEmail(r); err != nil {
				return errorResponse(invalidRequestBody)
			}
			return nil
		},
	},
}

// Check는 요청을 검사해 넘기지 않을 요청이면 거절 응답을, 넘길 요청이면 넘길 본문을 돌려준다. body는 본문을 읽는 요청
// (Request.ReadsBody)이면 다 받은 본문이고, 본문 없이 검사하는 요청이면 nil이다(빈 본문으로 본다). 본문을 읽는 요청은
// 읽은 제출(submission.Submission)로 다시 만든 본문을 넘긴다.
func (rules *Rules) Check(ctx context.Context, req *Request, body []byte) (refusal *Refusal, forwarded []byte) {
	r := newRequest(req, body)
	for _, step := range CheckSteps {
		if refusal := step.refuse(rules, ctx, r); refusal != nil {
			return refusal, nil
		}
	}
	if r.submission == nil {
		return nil, body
	}
	forwarded, err := r.submission.Encode()
	if err != nil {
		return errorResponse(invalidRequestBody), nil
	}
	return nil, forwarded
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
