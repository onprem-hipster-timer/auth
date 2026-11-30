package policy

import (
	"context"
	"encoding/json/v2"
	"log"
	"net/http"
	"net/url"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/onprem-hipster-timer/auth/internal/outbound"
)

// whoami 호출의 연결·응답 시간 상한과 메일 복구 세션의 인증 방법.
const (
	WhoamiConnectTimeout = 3 * time.Second
	WhoamiTimeout        = 15 * time.Second
	// 메일로 받은 복구 코드로 만든 세션의 인증 방법 (whoami의 authentication_methods).
	emailRecoveryMethod = "code_recovery"
)

// SessionLookup은 Kratos 공개 API의 /sessions/whoami로 세션 토큰이나 쿠키의 세션을 찾는다.
// 연결은 3초, 응답은 15초까지 기다린다. 리다이렉트는 따라가지 않는다.
type SessionLookup struct {
	url    string
	client *http.Client
}

// NewSessionLookup은 publicURL(예: http://127.0.0.1:4433)의 /sessions/whoami를 묻는 SessionLookup이다.
func NewSessionLookup(publicURL string) *SessionLookup {
	return &SessionLookup{
		url:    publicURL + "/sessions/whoami",
		client: outbound.NewClient(WhoamiConnectTimeout, WhoamiTimeout),
	}
}

// session은 X-Session-Token token과 Cookie 헤더 cookie(빈 값이면 보내지 않는다)로 찾은 세션이다. Kratos는 두 헤더가 함께
// 있으면 X-Session-Token의 세션을 찾는다. Kratos가 200이 아니거나 JSON이 아닌 본문으로 답하면 nil이다.
// Kratos에 닿지 않거나 시간 안에 답하지 않으면 err다.
func (l *SessionLookup) session(ctx context.Context, token, cookie string) (any, error) {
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
	var session any
	if status == http.StatusOK && json.Unmarshal(body, &session) == nil {
		return session, nil
	}
	return nil, nil
}

// IdentityID는 X-Session-Token token과 Cookie 헤더 cookie로 찾은 세션의 identity id다. 세션이 없으면 빈 값이다.
// Kratos에 닿지 않거나 시간 안에 답하지 않으면 err다.
func (l *SessionLookup) IdentityID(ctx context.Context, token, cookie string) (string, error) {
	session, err := l.session(ctx, token, cookie)
	if err != nil {
		return "", err
	}
	return sessionIdentityID(session), nil
}

// settingsRefusal은 GET 밖의 설정 제출이 메일 복구 코드로 본인 확인한 세션의 비밀번호 변경이나, Guest가 켜져 있을 때
// 게스트 세션의 profile 제출이 아니면 거절 응답을 돌려준다. 넘길 제출이면 그 세션의 identity id(없으면 빈 값)와
// 게스트 세션인지(Guest가 켜져 있을 때만 true)를 돌려준다.
//
//   - 본문의 method(키는 대소문자까지 같게)가 password 하나가 아니고, Guest가 켜져 있을 때 profile 하나도 아니면
//     403 settings_require_email_recovery
//   - X-Session-Token과 Cookie가 모두 없거나 비면 Kratos에 묻지 않고 403. 있으면 두 헤더를 그대로 whoami에 보낸다
//   - profile: whoami 세션의 identity.schema_id가 Guest.SchemaID이고 identity.id와 traits.handle이 있으며, 본문의
//     traits.handle이 세션의 handle과 같으면(sameHandle) 전달한다(인증 방법은 보지 않는다). handle이 다르면
//     403 guest_handle_immutable, 그 밖에는 403 settings_require_email_recovery
//   - password: whoami 세션의 authentication_methods 마지막 방법이 code_recovery가 아니면 403
//     (세션이 없거나 끝났거나 whoami가 JSON 객체가 아닌 경우 포함)
//   - Kratos에 닿지 않거나 시간 안에 답하지 않으면 502
func (s *Server) settingsRefusal(
	ctx context.Context, r *request, body []byte,
) (refusal *extprocv3.ProcessingResponse, identityID string, guest bool) {
	method := submittedMethod(r.contentType, body)
	guestProfile := method == "profile" && s.Guest != nil
	if method != "password" && !guestProfile || r.sessionToken == "" && r.cookie == "" {
		return errorResponse(settingsForbidden), "", false
	}
	session, err := s.Sessions.session(ctx, r.sessionToken, r.cookie)
	if err != nil {
		log.Printf("Kratos 공개 API에 닿지 않음: %v", err)
		return errorResponse(sessionUnavailable), "", false
	}
	if guestProfile {
		id := sessionIdentityID(session)
		current, hasHandle := sessionHandle(session)
		switch {
		case id == "" || !s.guestSession(session) || !hasHandle:
			return errorResponse(settingsForbidden), "", false
		case !sameHandle(current, r.contentType, body):
			return errorResponse(guestHandleImmutable), "", false
		}
		return nil, id, true
	}
	if lastAuthenticationMethod(session) != emailRecoveryMethod {
		log.Printf("메일 복구 세션이 아닌 설정 제출을 거절함")
		return errorResponse(settingsForbidden), "", false
	}
	return nil, sessionIdentityID(session), s.Guest != nil && s.guestSession(session)
}

// guestSession은 whoami 세션의 identity.schema_id가 Guest.SchemaID인지 답한다.
func (s *Server) guestSession(session any) bool {
	top, _ := session.(map[string]any)
	identity, _ := top["identity"].(map[string]any)
	schemaID, isString := identity["schema_id"].(string)
	return isString && schemaID == s.Guest.SchemaID
}

// sessionHandle은 whoami 세션의 identity.traits.handle이다. 문자열이 아니면 ok가 false다.
func sessionHandle(session any) (handle string, ok bool) {
	top, _ := session.(map[string]any)
	identity, _ := top["identity"].(map[string]any)
	traits, _ := identity[traitsField].(map[string]any)
	handle, ok = traits[handleField].(string)
	return handle, ok
}

// sameHandle은 본문의 traits.handle이 하나뿐인 문자열이고, normalizeIdentifier로 맞춘 값이 세션의 handle current와 같은지
// 답한다. 게스트의 설정 변경은 handle을 변경할 수 없다.
func sameHandle(current, contentType string, body []byte) bool {
	found := submittedValues(contentType, body, []string{traitsField, handleField})
	if len(found) != 1 {
		return false
	}
	submitted, isString := found[0].(string)
	return isString && normalizeIdentifier(submitted) == normalizeIdentifier(current)
}

// submittedMethod는 읽을 수 있는 본문(readableBody)의 method다. 폼은 method 필드가 하나일 때, JSON은 최상위 method가
// 문자열일 때만 그 값이고, 아니면 빈 값이다.
func submittedMethod(contentType string, body []byte) string {
	if mediaType(contentType) == formMediaType {
		values, _ := url.ParseQuery(string(body))
		if len(values["method"]) == 1 {
			return values["method"][0]
		}
		return ""
	}
	data, _ := decodeJSON(body)
	top, _ := data.(map[string]any)
	method, _ := top["method"].(string)
	return method
}

func lastAuthenticationMethod(session any) any {
	top, _ := session.(map[string]any)
	methods, _ := top["authentication_methods"].([]any)
	if len(methods) == 0 {
		return nil
	}
	last, _ := methods[len(methods)-1].(map[string]any)
	return last["method"]
}

// sessionIdentityID는 whoami 세션의 identity.id다. 비었거나 문자열이 아니면 빈 값이다.
func sessionIdentityID(session any) string {
	top, _ := session.(map[string]any)
	identity, _ := top["identity"].(map[string]any)
	id, _ := identity["id"].(string)
	return id
}

const (
	settingsForbiddenJSON = `{"error":{"id":"settings_require_email_recovery","code":403,"status":"Forbidden",` +
		`"reason":"비밀번호는 메일로 받은 코드로 본인 확인을 마친 뒤에만 바꿀 수 있습니다."}}`
	unavailableJSON          = `{"detail":"Authentication service unavailable"}`
	guestHandleImmutableJSON = `{"error":{"id":"guest_handle_immutable","code":403,"status":"Forbidden",` +
		`"reason":"게스트 계정의 handle은 변경할 수 없습니다."}}`
)
