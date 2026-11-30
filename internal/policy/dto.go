package policy

import (
	"time"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// Request는 Kratos로 가는 요청 하나다.
type Request struct {
	// Method와 Path는 요청의 메서드와 layout.IdentityPrefix를 뗀 경로(쿼리 문자열 포함)다
	Method, Path string
	ContentType  string
	// ClientIP는 제출을 세고 접근 기록에 남기는 클라이언트 주소다
	ClientIP string
	// SessionToken, Cookie, TurnstileToken은 X-Session-Token, Cookie, X-Turnstile-Token 헤더 값이다
	SessionToken, Cookie, TurnstileToken string
}

// ReadsBody는 본문을 다 받은 뒤에 검사할 요청인지 답한다. 그 밖의 요청은 본문 없이 검사한다.
func (req *Request) ReadsBody() bool {
	return newRequest(req, nil).readsBody()
}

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

// CheckStep은 제출 검사(Rules.Check)의 한 단계다. Requests는 단계가 보는 요청과 하는 일, Responses는 거절할 때 답하는 응답,
// Setting은 단계를 켜고 끄는 환경 변수다(nil이면 늘 본다).
type CheckStep struct {
	Name      string
	Requests  string
	Responses []Response
	Setting   *envvar.Var
	refuse    refuseFunc
}

// Guest는 게스트 규칙의 설정이다. Rules.Guest가 nil이면 게스트 규칙이 꺼져 있다(GUEST_ENABLED=false).
type Guest struct {
	// SchemaID는 Kratos의 게스트 identity schema id다(KRATOS_GUEST_SCHEMA_ID)
	SchemaID  string
	Turnstile TokenVerifier
}

// Limits는 요청 제한의 허용 횟수와 집계 기간이다. 제출은 키마다 지난 Window 안에 허용 횟수만큼 받는다. 키는 셋이다
//   - 메서드와 클라이언트 IP: PerIP번
//   - 메서드, 클라이언트 IP, 제출 경로, 식별자(normalizeIdentifier): PerIdentifier번
//   - 메서드와 설정 제출 세션의 identity(identity id가 없으면 클라이언트 IP): PerIdentity번
type Limits struct {
	PerIP, PerIdentifier, PerIdentity int
	Window                            time.Duration
}

// SubmitMethod는 제출 경로가 받는 method 하나와 그 method가 정의한 최상위 필드다.
type SubmitMethod = submission.Method

// SubmitField는 최상위 필드 하나다. Kind는 JSON 값의 형식(문자열, 불리언, 객체)이다.
type SubmitField = submission.Field
