// Package policy는 Kratos 공개 API 요청의 규칙이다. 요청을 그대로 넘길지, 거절할지, 본문을 바꿔 넘길지 정하고, Kratos가 답한 뒤에
// 할 일이 있는 요청을 가린다. 규칙은 layout.IdentityPrefix를 뗀 Kratos 쪽 경로로 본다. Envoy와 주고받는 일은 internal/extproc가 한다.
//
//   - 제출 검사(Rules.Check): CheckSteps의 순서로 보고 처음 걸린 단계의 응답으로 답한다. 본문을 읽는 요청(Request.ReadsBody)은
//     본문이 다 온 뒤에 한 번 읽어(internal/submission) 검사하고, 읽은 값으로 다시 만든 본문을 넘긴다. 소셜 로그인 제출은 traits.email을 뺀다
//   - 메일 제출: 메일을 큐에 넣는 POST(Request.MailSubmit)에 Kratos가 200이나 303으로 답하면(MailSubmitAccepted) 응답을 내보내기 전에
//     메일 제출 훅을 부른다
package policy

import (
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/inspect"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// Rules는 규칙이 묻는 곳과 설정이다.
type Rules struct {
	// LimitIdentifiers가 true이면 Check가 식별자별 요청 제한의 키를 돌려준다(RATE_LIMIT_ENABLED)
	LimitIdentifiers bool
	// Sessions는 설정 제출의 세션을 찾는다
	Sessions SessionFinder
	// Guest가 nil이면 게스트 규칙이 꺼져 있다
	Guest *Guest
	// SecondFactor가 true이면 2단계 인증(TOTP, 복구 코드) 규칙을 켠다(SECOND_FACTOR_ENABLED)
	SecondFactor bool
	// Turnstile은 확인할 제출(게스트 제출, 2단계 인증 제출)의 Turnstile 토큰을 확인한다. TURNSTILE_SECRET_KEY가 없으면 nil이다
	Turnstile TokenVerifier
}

// request는 검사하는 요청이다. submission, verify는 앞 단계가 채우고 뒤 단계가 읽는다.
type request struct {
	method, path, contentType string
	submitPath                string // 쿼리 문자열을 뗀 경로의 검사 경로(submitPath)
	sessionToken              string // X-Session-Token
	cookie                    string // Cookie
	turnstileToken            string // X-Turnstile-Token
	verify                    bool   // Turnstile을 확인할 제출(게스트 handle 로그인, 게스트 세션의 설정 제출, 2단계 인증 설정 제출)
	body                      []byte // 받은 본문(본문 없이 검사하는 요청은 nil)
	submission                *submission.Submission
}

func newRequest(req *Request, body []byte) *request {
	return &request{
		body:           body,
		method:         req.Method,
		path:           req.Path,
		contentType:    req.ContentType,
		submitPath:     inspect.SubmitPath(inspect.PathOnly(req.Path)),
		sessionToken:   req.SessionToken,
		cookie:         req.Cookie,
		turnstileToken: req.TurnstileToken,
	}
}

// settingsSubmit은 GET 밖의 설정 제출인지 답한다.
func (r *request) settingsSubmit() bool {
	return r.method != http.MethodGet && r.submitPath == layout.SettingsSubmitPath
}

// readsBody는 본문을 다 받은 뒤에 검사할 요청인지 답한다.
func (r *request) readsBody() bool {
	return r.method != http.MethodGet && inspect.Inspected(r.submitPath)
}

// secondFactorLogin은 SecondFactor가 켜져 있을 때 GET 밖의 로그인 제출의 method가 2단계 인증(totp, lookup_secret)인지 답한다.
func (rules *Rules) secondFactorLogin(r *request) bool {
	return rules.SecondFactor && r.method != http.MethodGet && r.submitPath == layout.LoginSubmitPath &&
		r.submission != nil && submission.SecondFactorMethod(r.submission.Method())
}
