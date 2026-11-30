package policy

import (
	"context"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/envvar"
	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// Response는 Kratos로 넘기지 않고 바로 답하는 응답의 상태와 JSON 본문이다.
type Response struct {
	Status int
	Body   string
}

// Refusal은 거절한 요청에 바로 답하는 응답이다. Headers는 응답에 그 순서대로 설정하는 헤더다.
type Refusal struct {
	Response
	Headers []Header
}

// Header는 응답 헤더 하나의 소문자 이름과 값이다.
type Header struct {
	Name, Value string
}

// Content-Type 헤더의 소문자 이름.
const contentTypeHeader = "content-type"

const unreadableBodyJSON = `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request",` +
	`"reason":"요청 본문을 읽을 수 없습니다."}}`

// errorResponse는 resp의 상태와 JSON 본문으로 답하는 거절 응답이다.
func errorResponse(resp Response) *Refusal {
	return &Refusal{Response: resp, Headers: []Header{{contentTypeHeader, jsonMediaType}}}
}

// 제출 검사가 답하는 응답. 요청 한도의 본문은 retry_after 자리(%d)를 채워 쓴다.
var (
	tooManyRequests        = Response{http.StatusTooManyRequests, rateLimitedJSON}
	invalidRequestBody     = Response{http.StatusBadRequest, unreadableBodyJSON}
	invalidIdentifier      = Response{http.StatusBadRequest, invalidIdentifierJSON}
	addressNotAccepted     = Response{http.StatusBadRequest, addressNotAcceptedJSON}
	settingsForbidden      = Response{http.StatusForbidden, settingsForbiddenJSON}
	guestHandleImmutable   = Response{http.StatusForbidden, guestHandleImmutableJSON}
	sessionUnavailable     = Response{http.StatusBadGateway, unavailableJSON}
	limitStoreUnavailable  = Response{http.StatusBadGateway, unavailableJSON}
	guestVerifyFailed      = Response{http.StatusForbidden, guestVerificationFailedJSON}
	guestVerifyUnavailable = Response{http.StatusServiceUnavailable, guestVerificationUnavailableJSON}
)

// CheckStep은 제출 검사(Rules.Check)의 한 단계다. Requests는 단계가 보는 요청과 하는 일, Responses는 거절할 때 답하는 응답,
// Setting은 단계를 켜고 끄는 환경 변수다(nil이면 늘 본다).
type CheckStep struct {
	Name      string
	Requests  string
	Responses []Response
	Setting   *envvar.Var
	refuse    func(rules *Rules, ctx context.Context, r *request, body *[]byte) *Refusal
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
		refuse: func(rules *Rules, ctx context.Context, r *request, _ *[]byte) *Refusal {
			if rules.Counter == nil || !counted(r) {
				return nil
			}
			return rules.limitRefusal(ctx, r.method+" "+r.clientIP, rules.Limits.PerIP)
		},
	},
	{
		Name: "본문 형식",
		Requests: "셀프서비스 제출 경로의 GET 이외 요청. 본문을 JSON 객체나 폼으로 해석할 수 없거나, " +
			"대소문자만 다른 키가 중복되거나, traits가 객체가 아니면 거부한다",
		Responses: []Response{invalidRequestBody},
		refuse: func(_ *Rules, _ context.Context, r *request, body *[]byte) *Refusal {
			if r.readsBody() && !readableBody(r.contentType, *body) {
				return errorResponse(invalidRequestBody)
			}
			return nil
		},
	},
	{
		Name:      "식별자 문자",
		Requests:  "로그인, 회원 가입, 이메일 인증, 계정 복구의 GET 이외 요청. 식별자에 ASCII가 아닌 문자가 있으면 거부한다",
		Responses: []Response{invalidIdentifier},
		refuse: func(_ *Rules, _ context.Context, r *request, body *[]byte) *Refusal {
			if r.readsBody() && identifierRefused(r.submitPath, r.contentType, *body) {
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
		refuse: func(rules *Rules, ctx context.Context, r *request, body *[]byte) *Refusal {
			if rules.Counter == nil || !submitMethods[r.method] {
				return nil
			}
			if key, ok := identifierKey(r, *body); ok {
				return rules.limitRefusal(ctx, key, rules.Limits.PerIdentifier)
			}
			return nil
		},
	},
	{
		Name:      "쿼리 문자열",
		Requests:  "셀프서비스 제출 경로의 모든 요청. 쿼리 문자열에 flow 이외의 키가 있으면 거부한다(이메일 인증의 GET 요청은 code도 허용)",
		Responses: []Response{invalidRequestBody},
		refuse: func(_ *Rules, _ context.Context, r *request, _ *[]byte) *Refusal {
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
		refuse: func(rules *Rules, _ context.Context, r *request, body *[]byte) *Refusal {
			return rules.guestLoginRefusal(r, *body)
		},
	},
	{
		Name: "설정 변경 세션",
		Requests: "설정 변경의 GET 이외 요청. X-Session-Token이나 Cookie의 세션을 Kratos whoami로 조회한다. " +
			"복구 코드로 생성된 세션의 비밀번호 변경과, 게스트 기능이 활성화된 경우 게스트 세션의 profile 변경만 허용한다. " +
			"게스트 세션의 profile 변경은 traits.handle이 세션의 handle과 같을 때만 허용하고, 다르면 guest_handle_immutable로 응답한다. " +
			"게스트 세션의 요청은 게스트 요청으로 분류한다. Kratos에 연결할 수 없거나 제한 시간 안에 응답이 없는 경우에도 거부한다",
		Responses: []Response{settingsForbidden, guestHandleImmutable, sessionUnavailable},
		refuse: func(rules *Rules, ctx context.Context, r *request, body *[]byte) *Refusal {
			if !r.settingsSubmit() {
				return nil
			}
			refusal, identityID, guest := rules.settingsRefusal(ctx, r, *body)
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
		refuse: func(rules *Rules, ctx context.Context, r *request, _ *[]byte) *Refusal {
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
		refuse: func(rules *Rules, ctx context.Context, r *request, _ *[]byte) *Refusal {
			return rules.turnstileRefusal(ctx, r)
		},
	},
	{
		Name:      "게스트 주소",
		Requests:  "이메일 인증, 계정 복구의 GET 이외 요청. email이 @" + guestHandleDomain + " 주소이면 거부한다(게스트 기능 비활성화 시에도 적용)",
		Responses: []Response{addressNotAccepted},
		refuse: func(_ *Rules, _ context.Context, r *request, body *[]byte) *Refusal {
			if guestAddressRefused(r, *body) {
				return errorResponse(addressNotAccepted)
			}
			return nil
		},
	},
	{
		Name: "소셜 로그인",
		Requests: "회원 가입, 로그인의 GET 이외 요청. method가 oidc이면 본문에서 traits.email을 제거하고 전달한다. " +
			"본문을 수정할 수 없으면 거부한다",
		Responses: []Response{invalidRequestBody},
		refuse: func(_ *Rules, _ context.Context, r *request, body *[]byte) *Refusal {
			if r.method == http.MethodGet || !oidcSubmitPaths[r.submitPath] {
				return nil
			}
			cleaned, ok := withoutOIDCEmail(r.contentType, *body)
			if !ok {
				return errorResponse(invalidRequestBody)
			}
			*body = cleaned
			return nil
		},
	},
}

// Check는 요청을 검사해 넘기지 않을 요청이면 거절 응답을, 넘길 요청이면 넘길 본문을 돌려준다. body는 본문을 읽는 요청
// (Request.ReadsBody)이면 다 받은 본문이고, 본문 없이 검사하는 요청이면 nil이다(빈 본문으로 본다).
func (rules *Rules) Check(ctx context.Context, req *Request, body []byte) (refusal *Refusal, forwarded []byte) {
	r := newRequest(req)
	for _, step := range CheckSteps {
		if refusal := step.refuse(rules, ctx, r, &body); refusal != nil {
			return refusal, nil
		}
	}
	return nil, body
}
