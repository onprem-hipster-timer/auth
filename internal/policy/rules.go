// Package policy는 Kratos 공개 API 요청의 규칙이다. 요청을 그대로 넘길지, 거절할지, 본문을 바꿔 넘길지 정하고, Kratos가 답한 뒤에
// 할 일이 있는 요청을 가린다. 규칙은 layout.IdentityPrefix를 뗀 Kratos 쪽 경로로 본다. Envoy와 주고받는 일은 internal/extproc가 한다.
//
//   - 제출 검사(Rules.Check): CheckSteps의 순서로 보고 처음 걸린 단계의 응답으로 답한다. 본문을 읽는 요청(Request.ReadsBody)은
//     본문이 다 온 뒤에 한 번 읽어(internal/submission) 검사하고, 읽은 값으로 다시 만든 본문을 넘긴다. 소셜 로그인 제출은 traits.email을 뺀다
//   - 메일 제출: 메일을 큐에 넣는 POST(Request.MailSubmit)에 Kratos가 200이나 303으로 답하면(MailSubmitAccepted) 응답을 내보내기 전에
//     메일 제출 훅을 부른다
//   - 접근 기록: 로그인·가입 POST(Request.AccessEvent)에 Kratos가 200으로 답하면 응답 본문의 identity id로 남긴다.
//     422 browser_location_change_required(브라우저 로그인 뒤 Hydra로 이동)로 답하면 응답이 설정한 쿠키로 whoami를 물어
//     세션의 identity id로 남긴다(Rules.AccessIdentity)
package policy

import (
	"net/http"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// Rules는 규칙이 묻는 곳과 설정이다.
type Rules struct {
	// Counter가 nil이면 제출을 세지 않는다
	Counter Counter
	// Limits는 Counter로 셀 때의 허용 횟수와 집계 기간이다
	Limits Limits
	// Sessions는 설정 제출과 접근 기록의 세션을 찾는다
	Sessions SessionFinder
	// Guest가 nil이면 게스트 규칙이 꺼져 있다
	Guest *Guest
}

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

// request는 검사하는 요청이다. submission, identityID, guest는 앞 단계가 채우고 뒤 단계가 읽는다.
type request struct {
	method, path, contentType string
	submitPath                string // 쿼리 문자열을 뗀 경로의 검사 경로(submitPath)
	clientIP                  string
	identityID                string // 설정 제출 세션의 identity id (없으면 빈 값)
	sessionToken              string // X-Session-Token
	cookie                    string // Cookie
	turnstileToken            string // X-Turnstile-Token
	guest                     bool   // 게스트 handle 로그인이나 게스트 세션의 설정 제출(Turnstile을 확인한다)
	body                      []byte // 받은 본문(본문 없이 검사하는 요청은 nil)
	submission                *submission.Submission
}

func newRequest(req *Request, body []byte) *request {
	return &request{
		body:           body,
		method:         req.Method,
		path:           req.Path,
		contentType:    req.ContentType,
		submitPath:     submitPath(pathOnly(req.Path)),
		clientIP:       req.ClientIP,
		sessionToken:   req.SessionToken,
		cookie:         req.Cookie,
		turnstileToken: req.TurnstileToken,
	}
}

// pathOnly는 경로에서 쿼리 문자열을 뗀 것이다.
func pathOnly(path string) string {
	return strings.SplitN(path, "?", 2)[0]
}

// settingsSubmit은 GET 밖의 설정 제출인지 답한다.
func (r *request) settingsSubmit() bool {
	return r.method != http.MethodGet && r.submitPath == layout.SettingsSubmitPath
}

// readsBody는 본문을 다 받은 뒤에 검사할 요청인지 답한다.
func (r *request) readsBody() bool {
	return r.method != http.MethodGet && inspectedSubmitPaths[r.submitPath]
}
