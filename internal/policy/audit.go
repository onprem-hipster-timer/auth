package policy

import (
	"encoding/json/v2"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// 성공하면 접근 기록을 남기는 제출 경로와 그 이벤트.
var accessEvents = map[string]string{
	layout.LoginSubmitPath:        "login",
	layout.RegistrationSubmitPath: "registration",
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
