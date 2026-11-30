package policy

import (
	"context"
	"encoding/json/v2"
	"log"
	"net/http"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// 성공하면 접근 기록을 남기는 제출 경로와 그 이벤트.
var accessEvents = map[string]string{
	layout.LoginSubmitPath:        "login",
	layout.RegistrationSubmitPath: "registration",
}

// AccessEvent는 Kratos가 답하면 접근 기록을 남길 요청(로그인·가입 POST)의 이벤트다. 남기지 않을 요청이면 빈 값이다.
func (req *Request) AccessEvent() string {
	if req.Method != http.MethodPost {
		return ""
	}
	return accessEvents[newRequest(req, nil).submitPath]
}

// AccessIdentity는 접근 기록을 남길 요청에 Kratos가 답한 응답(상태 status, Set-Cookie 값 setCookies, 본문 body)에서 기록에
// 남길 identity id다. 빈 값이면 남기지 않는다.
//
//   - 200: 응답 본문의 identity id(responseIdentityID)
//   - 422 browser_location_change_required이고 응답에 Set-Cookie가 있으면: 그 쿠키로 Sessions가 찾은 세션의 identity id.
//     Kratos에 닿지 않으면 로그만 남긴다
//
// 그 밖의 응답이나 identity id가 없는 응답은 빈 값이다.
func (rules *Rules) AccessIdentity(ctx context.Context, status string, setCookies []string, body []byte) string {
	switch {
	case status == "200":
		return responseIdentityID(body)
	case status == "422" && browserLocationChange(body) && len(setCookies) > 0:
		session, err := rules.Sessions.Session(ctx, "", cookieHeader(setCookies))
		if err != nil {
			log.Printf("Kratos 공개 API에 닿지 않음: %v", err)
			return ""
		}
		return sessionIdentityID(session)
	}
	return ""
}

// responseIdentityID는 Kratos 로그인·가입 응답의 identity id(session.identity.id, 없으면 identity.id)다.
// 읽을 수 없거나 비었으면 빈 값이다.
func responseIdentityID(body []byte) string {
	var data any
	if json.Unmarshal(body, &data) != nil {
		return ""
	}
	top, _ := data.(map[string]any)
	for _, holder := range []any{top["session"], top} {
		object, _ := holder.(map[string]any)
		identity, _ := object["identity"].(map[string]any)
		if id, _ := identity["id"].(string); id != "" {
			return id
		}
	}
	return ""
}

// browserLocationChange는 Kratos 응답 본문의 error.id가 browser_location_change_required인지 답한다. 브라우저 로그인 플로우가
// Hydra의 로그인 요청을 수락한 뒤 브라우저를 Hydra로 보낼 때의 응답이다.
func browserLocationChange(body []byte) bool {
	var data struct {
		Error struct {
			ID string `json:"id"`
		} `json:"error"`
	}
	return json.Unmarshal(body, &data) == nil && data.Error.ID == "browser_location_change_required"
}

// cookieHeader는 Set-Cookie 값들의 이름=값을 이어 붙인 Cookie 헤더 값이다.
func cookieHeader(setCookies []string) string {
	pairs := make([]string, 0, len(setCookies))
	for _, c := range setCookies {
		pair, _, _ := strings.Cut(c, ";")
		pairs = append(pairs, strings.TrimSpace(pair))
	}
	return strings.Join(pairs, "; ")
}
