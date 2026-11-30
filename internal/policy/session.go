package policy

import (
	"context"
	"log"
	"net/url"

	"github.com/onprem-hipster-timer/auth/internal/kratosapi"
)

// SessionFinder는 X-Session-Token token과 Cookie 헤더 cookie로 세션을 찾는다(internal/whoami). Session은 Kratos whoami가 답한
// 세션이고, 세션이 없으면 nil이다. Kratos에 닿지 않거나 시간 안에 답하지 않으면 err다.
type SessionFinder interface {
	Session(ctx context.Context, token, cookie string) (*kratosapi.Session, error)
}

// 메일로 받은 복구 코드로 만든 세션의 인증 방법 (whoami의 authentication_methods).
const emailRecoveryMethod = kratosapi.SessionAuthenticationMethodMethodCodeRecovery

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
//     (세션이 없거나 끝났거나 whoami 본문을 세션으로 읽을 수 없는 경우 포함)
//   - Kratos에 닿지 않거나 시간 안에 답하지 않으면 502
func (rules *Rules) settingsRefusal(
	ctx context.Context, r *request, body []byte,
) (refusal *Refusal, identityID string, guest bool) {
	method := submittedMethod(r.contentType, body)
	guestProfile := method == "profile" && rules.Guest != nil
	if method != "password" && !guestProfile || r.sessionToken == "" && r.cookie == "" {
		return errorResponse(settingsForbidden), "", false
	}
	session, err := rules.Sessions.Session(ctx, r.sessionToken, r.cookie)
	if err != nil {
		log.Printf("Kratos 공개 API에 닿지 않음: %v", err)
		return errorResponse(sessionUnavailable), "", false
	}
	if guestProfile {
		id := sessionIdentityID(session)
		current, hasHandle := sessionHandle(session)
		switch {
		case id == "" || !rules.guestSession(session) || !hasHandle:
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
	return nil, sessionIdentityID(session), rules.Guest != nil && rules.guestSession(session)
}

// guestSession은 whoami 세션의 identity.schema_id가 Guest.SchemaID인지 답한다.
func (rules *Rules) guestSession(session *kratosapi.Session) bool {
	identity := sessionIdentity(session)
	return identity != nil && identity.SchemaId == rules.Guest.SchemaID
}

// sessionIdentity는 whoami 세션의 identity다. 세션이나 identity가 없으면 nil이다.
func sessionIdentity(session *kratosapi.Session) *kratosapi.Identity {
	if session == nil {
		return nil
	}
	return session.Identity
}

// sessionIdentityID는 whoami 세션의 identity.id다. 없으면 빈 값이다.
func sessionIdentityID(session *kratosapi.Session) string {
	if identity := sessionIdentity(session); identity != nil {
		return identity.Id
	}
	return ""
}

// sessionHandle은 whoami 세션의 identity.traits.handle이다. 문자열이 아니면 ok가 false다.
func sessionHandle(session *kratosapi.Session) (handle string, ok bool) {
	identity := sessionIdentity(session)
	if identity == nil {
		return "", false
	}
	traits, _ := identity.Traits.(map[string]any)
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

// lastAuthenticationMethod는 whoami 세션의 authentication_methods 마지막 방법이다. 없으면 빈 값이다.
func lastAuthenticationMethod(session *kratosapi.Session) kratosapi.SessionAuthenticationMethodMethod {
	if session == nil || session.AuthenticationMethods == nil || len(*session.AuthenticationMethods) == 0 {
		return ""
	}
	last := (*session.AuthenticationMethods)[len(*session.AuthenticationMethods)-1]
	if last.Method == nil {
		return ""
	}
	return *last.Method
}
