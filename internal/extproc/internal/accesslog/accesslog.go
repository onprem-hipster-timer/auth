// Package accesslog는 계정 접근 기록 한 줄을 쓴다. 어떤 응답에 기록을 남길지는 정하지 않는다(internal/policy).
package accesslog

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"time"
)

// accessRecord는 계정 접근 기록 한 줄이다. 이메일 등 다른 값은 넣지 않는다.
type accessRecord struct {
	Audit      string  `json:"audit"`
	Event      string  `json:"event"`
	IdentityID string  `json:"identity_id"`
	IP         *string `json:"ip"`
	At         string  `json:"at"`
}

// Write는 event의 접근 기록을 JSON 한 줄로 w에 쓴다. ip가 비면 null이다.
// at은 UTC ISO 8601(마이크로초가 0이 아니면 여섯 자리, 오프셋 +00:00)이다.
func Write(w io.Writer, event, identityID, ip string, at time.Time) error {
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
