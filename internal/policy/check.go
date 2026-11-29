package policy

import (
	"context"
	"net/http"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// Response는 Kratos로 넘기지 않고 바로 답하는 응답의 상태와 JSON 본문이다.
type Response struct {
	Status typev3.StatusCode
	Body   string
}

// 제출 검사가 답하는 응답. 요청 한도의 본문은 retry_after 자리(%d)를 채워 쓴다.
var (
	tooManyRequests        = Response{typev3.StatusCode_TooManyRequests, rateLimitedJSON}
	invalidRequestBody     = Response{typev3.StatusCode_BadRequest, unreadableBodyJSON}
	invalidIdentifier      = Response{typev3.StatusCode_BadRequest, invalidIdentifierJSON}
	addressNotAccepted     = Response{typev3.StatusCode_BadRequest, addressNotAcceptedJSON}
	settingsForbidden      = Response{typev3.StatusCode_Forbidden, settingsForbiddenJSON}
	sessionUnavailable     = Response{typev3.StatusCode_BadGateway, unavailableJSON}
	limitStoreUnavailable  = Response{typev3.StatusCode_BadGateway, unavailableJSON}
	guestVerifyFailed      = Response{typev3.StatusCode_Forbidden, guestVerificationFailedJSON}
	guestVerifyUnavailable = Response{typev3.StatusCode_ServiceUnavailable, guestVerificationUnavailableJSON}
)

// CheckStep은 제출 검사(check)의 한 단계다. Requests는 단계가 보는 요청과 하는 일, Responses는 거절할 때 답하는 응답,
// Setting은 단계를 켜고 끄는 환경 변수다(nil이면 늘 본다).
type CheckStep struct {
	Name      string
	Requests  string
	Responses []Response
	Setting   *EnvVar
	refuse    func(s *Server, ctx context.Context, r *request, body *[]byte) *extprocv3.ProcessingResponse
}

// CheckSteps는 check가 보는 순서대로 둔 단계다. check는 처음 걸린 단계의 응답으로 답하고, 모두 지나면 본문을 넘긴다.
var CheckSteps = []CheckStep{
	{
		Name: "요청 한도",
		Requests: "`" + layout.IdentityPrefix + "` 아래 요청 가운데 셀프서비스 제출 경로의 GET과, 설정 제출을 뺀 POST·PUT·PATCH·DELETE. " +
			"메서드와 클라이언트 IP마다 센다. 세는 값을 둔 저장소를 쓸 수 없어도 거절한다",
		Responses: []Response{tooManyRequests, limitStoreUnavailable},
		Setting:   &RateLimitEnabledEnv,
		refuse: func(s *Server, ctx context.Context, r *request, _ *[]byte) *extprocv3.ProcessingResponse {
			if s.Limiter == nil || !counted(r) {
				return nil
			}
			return s.Limiter.refusal(ctx, r.method+" "+r.clientIP, SubmitLimit)
		},
	},
	{
		Name:      "본문의 표현",
		Requests:  "셀프서비스 제출 경로로 가는 GET 밖의 제출. 본문이 JSON 객체나 폼으로 읽히지 않거나, 대소문자만 다른 키가 겹치거나, traits가 객체가 아니면 거절한다",
		Responses: []Response{invalidRequestBody},
		refuse: func(_ *Server, _ context.Context, r *request, body *[]byte) *extprocv3.ProcessingResponse {
			if r.readsBody() && !readableBody(r.contentType, *body) {
				return errorResponse(invalidRequestBody)
			}
			return nil
		},
	},
	{
		Name:      "식별자의 문자",
		Requests:  "GET 밖의 로그인·가입·인증·복구 제출. 식별자가 ASCII 밖의 문자를 담으면 거절한다",
		Responses: []Response{invalidIdentifier},
		refuse: func(_ *Server, _ context.Context, r *request, body *[]byte) *extprocv3.ProcessingResponse {
			if r.readsBody() && identifierRefused(r.submitPath, r.contentType, *body) {
				return errorResponse(invalidIdentifier)
			}
			return nil
		},
	},
	{
		Name: "식별자의 요청 한도",
		Requests: "POST·PUT·PATCH·DELETE 로그인·가입·인증·복구 제출. 메서드, 클라이언트 IP, 제출 경로, 식별자(앞뒤 ASCII 공백을 떼고 소문자로 맞춘 값)마다 센다. " +
			"세는 값을 둔 저장소를 쓸 수 없어도 거절한다",
		Responses: []Response{tooManyRequests, limitStoreUnavailable},
		Setting:   &RateLimitEnabledEnv,
		refuse: func(s *Server, ctx context.Context, r *request, body *[]byte) *extprocv3.ProcessingResponse {
			if s.Limiter == nil || !submitMethods[r.method] {
				return nil
			}
			if key, ok := identifierKey(r, *body); ok {
				return s.Limiter.refusal(ctx, key, IdentifierSubmitLimit)
			}
			return nil
		},
	},
	{
		Name:      "쿼리 문자열",
		Requests:  "셀프서비스 제출 경로의 모든 메서드. 쿼리 문자열의 키가 flow 하나가 아니면 거절한다(인증 경로의 GET은 code도 받는다)",
		Responses: []Response{invalidRequestBody},
		refuse: func(_ *Server, _ context.Context, r *request, _ *[]byte) *extprocv3.ProcessingResponse {
			if queryRefused(r.method, r.path) {
				return errorResponse(invalidRequestBody)
			}
			return nil
		},
	},
	{
		Name:      "게스트 handle 로그인",
		Requests:  "GET 밖의 로그인 제출. 식별자가 둘 이상이면 거절하고, 식별자가 @" + guestHandleDomain + " 주소면 게스트 제출로 본다",
		Responses: []Response{invalidRequestBody},
		Setting:   &GuestEnabledEnv,
		refuse: func(s *Server, _ context.Context, r *request, body *[]byte) *extprocv3.ProcessingResponse {
			return s.guestLoginRefusal(r, *body)
		},
	},
	{
		Name: "설정 제출의 세션",
		Requests: "GET 밖의 설정 제출. X-Session-Token의 세션을 Kratos whoami로 찾아, 메일 복구 코드로 만든 세션의 비밀번호 변경과 " +
			"(게스트 규칙이 켜져 있으면) 게스트 세션의 profile 제출만 넘긴다. 게스트 세션의 제출은 게스트 제출로 본다. Kratos에 닿지 않거나 시간 안에 답하지 않아도 거절한다",
		Responses: []Response{settingsForbidden, sessionUnavailable},
		refuse: func(s *Server, ctx context.Context, r *request, body *[]byte) *extprocv3.ProcessingResponse {
			if !r.settingsSubmit() {
				return nil
			}
			refusal, identityID, guest := s.settingsRefusal(ctx, r, *body)
			r.identityID, r.guest = identityID, guest
			return refusal
		},
	},
	{
		Name: "설정 제출의 요청 한도",
		Requests: "앞 단계를 지난 POST·PUT·PATCH·DELETE 설정 제출. 메서드와 세션의 identity(identity id가 없으면 클라이언트 IP)마다 센다. " +
			"세는 값을 둔 저장소를 쓸 수 없어도 거절한다",
		Responses: []Response{tooManyRequests, limitStoreUnavailable},
		Setting:   &RateLimitEnabledEnv,
		refuse: func(s *Server, ctx context.Context, r *request, _ *[]byte) *extprocv3.ProcessingResponse {
			if s.Limiter == nil || !r.settingsSubmit() || !submitMethods[r.method] {
				return nil
			}
			key := r.method + " settings ip " + r.clientIP
			if r.identityID != "" {
				key = r.method + " settings identity " + r.identityID
			}
			return s.Limiter.refusal(ctx, key, SettingsSubmitLimit)
		},
	},
	{
		Name: "Turnstile",
		Requests: "앞 단계들이 게스트 제출로 본 로그인·설정 제출. X-Turnstile-Token이 없거나 길이 상한을 넘거나 Turnstile을 통과하지 못하거나 이미 받은 토큰이면 " +
			"guest_verification_failed로, Turnstile에 닿지 않거나 응답을 읽을 수 없으면 guest_verification_unavailable로 답한다",
		Responses: []Response{guestVerifyFailed, guestVerifyUnavailable},
		Setting:   &GuestEnabledEnv,
		refuse: func(s *Server, ctx context.Context, r *request, _ *[]byte) *extprocv3.ProcessingResponse {
			return s.turnstileRefusal(ctx, r)
		},
	},
	{
		Name:      "게스트 주소",
		Requests:  "GET 밖의 인증·복구 제출. email이 @" + guestHandleDomain + " 주소면 거절한다(게스트 규칙을 꺼도 본다)",
		Responses: []Response{addressNotAccepted},
		refuse: func(_ *Server, _ context.Context, r *request, body *[]byte) *extprocv3.ProcessingResponse {
			if guestAddressRefused(r, *body) {
				return errorResponse(addressNotAccepted)
			}
			return nil
		},
	},
	{
		Name:      "소셜 로그인 제출",
		Requests:  "GET 밖의 가입·로그인 제출. method가 oidc면 traits.email을 뺀 본문으로 넘긴다. 본문을 다시 쓸 수 없으면 거절한다",
		Responses: []Response{invalidRequestBody},
		refuse: func(_ *Server, _ context.Context, r *request, body *[]byte) *extprocv3.ProcessingResponse {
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

// check는 요청을 검사해 넘기지 않을 요청이면 거절 응답을, 넘길 요청이면 넘길 본문을 돌려준다.
func (s *Server) check(
	ctx context.Context, r *request, body []byte,
) (refusal *extprocv3.ProcessingResponse, forwarded []byte) {
	for _, step := range CheckSteps {
		if refusal := step.refuse(s, ctx, r, &body); refusal != nil {
			return refusal, nil
		}
	}
	return nil, body
}
