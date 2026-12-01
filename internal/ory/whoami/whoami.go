// Package whoami는 Kratos 공개 API의 /sessions/whoami로 세션 토큰이나 쿠키의 세션을 찾는다. policy 서비스와 인가 서비스가 쓴다.
package whoami

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/adapter/outbound"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// whoami 호출의 연결·응답 시간 상한.
const (
	ConnectTimeout = 3 * time.Second
	Timeout        = 15 * time.Second
)

// Lookup은 세션을 찾는다. 연결은 3초, 응답은 15초까지 기다린다. 리다이렉트는 따라가지 않는다.
type Lookup struct {
	url    string
	client *http.Client
}

// New는 publicURL(예: http://127.0.0.1:4433)의 /sessions/whoami를 묻는 Lookup이다.
func New(publicURL string) *Lookup {
	return &Lookup{
		url:    publicURL + "/sessions/whoami",
		client: outbound.NewClient(ConnectTimeout, Timeout),
	}
}

// Session은 X-Session-Token token과 Cookie 헤더 cookie(빈 값이면 보내지 않는다)로 찾은 세션이다. Kratos는 두 헤더가 함께
// 있으면 X-Session-Token의 세션을 찾는다. Kratos가 200이 아니거나 세션 JSON으로 읽을 수 없는 본문으로 답하면 nil이다.
// 모르는 필드는 무시한다. Kratos에 닿지 않거나 시간 안에 답하지 않으면 err다.
func (l *Lookup) Session(ctx context.Context, token, cookie string) (*kratosapi.Session, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.url, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("X-Session-Token", token)
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	req.Header.Set("Accept", "application/json")
	status, body, err := outbound.Fetch(l.client, req)
	if err != nil {
		return nil, err
	}
	var session kratosapi.Session
	if status == http.StatusOK && json.Unmarshal(body, &session) == nil {
		return &session, nil
	}
	return nil, nil
}

// IdentityID는 X-Session-Token token과 Cookie 헤더 cookie로 찾은 세션의 identity id다. 세션이 없으면 빈 값이다.
// Kratos에 닿지 않거나 시간 안에 답하지 않으면 err다.
func (l *Lookup) IdentityID(ctx context.Context, token, cookie string) (string, error) {
	session, err := l.Session(ctx, token, cookie)
	if err != nil {
		return "", err
	}
	return IdentityID(session), nil
}

// IdentityID는 세션의 identity.id다. 세션이나 identity가 없으면 빈 값이다.
func IdentityID(session *kratosapi.Session) string {
	if session == nil || session.Identity == nil {
		return ""
	}
	return session.Identity.Id
}
