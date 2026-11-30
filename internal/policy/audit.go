package policy

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// 성공하면 접근 기록을 남기는 제출 경로와 그 이벤트.
var accessEvents = map[string]string{
	layout.LoginSubmitPath:        "login",
	layout.RegistrationSubmitPath: "registration",
}

// accessRecord는 계정 접근 기록 한 줄이다. 이메일 등 다른 값은 넣지 않는다.
type accessRecord struct {
	Audit      string  `json:"audit"`
	Event      string  `json:"event"`
	IdentityID string  `json:"identity_id"`
	IP         *string `json:"ip"`
	At         string  `json:"at"`
}

// writeAccessRecord는 event의 접근 기록을 JSON 한 줄로 w에 쓴다. ip가 비면 null이다.
// at은 UTC ISO 8601(마이크로초가 0이 아니면 여섯 자리, 오프셋 +00:00)이다.
func writeAccessRecord(w io.Writer, event, identityID, ip string, at time.Time) error {
	record := accessRecord{Audit: "account_access", Event: event, IdentityID: identityID, At: isoformat(at)}
	if ip != "" {
		record.IP = &ip
	}
	line, err := json.Marshal(record)
	if err != nil {
		return err
	}
	_, err = w.Write(append(line, '\n'))
	return err
}

func isoformat(t time.Time) string {
	t = t.UTC()
	s := t.Format("2006-01-02T15:04:05")
	if micro := t.Nanosecond() / 1000; micro != 0 {
		s += fmt.Sprintf(".%06d", micro)
	}
	return s + "+00:00"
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
