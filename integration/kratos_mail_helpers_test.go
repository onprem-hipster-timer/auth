//go:build integration

package integration

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// mailSink는 통합 테스트의 SMTP 수신 서버(mailpit)의 HTTP API다.
const mailSink = "http://127.0.0.1:8025"

// 수신 서버가 받은 메일의 제목에 들어 있는 말. 이메일 인증 코드 메일과 계정 복구 코드 메일을 구분한다.
const (
	verificationMail = "to verify your account"
	recoveryMail     = "to recover access to your account"
)

// mailIDs는 수신 서버가 받은 email의 메일 중 제목에 subject가 들어 있는 메일의 id다.
func mailIDs(t *testing.T, email, subject string) []string {
	t.Helper()
	var list struct {
		Messages []struct {
			ID      string
			Subject string
			To      []struct{ Address string }
		}
	}
	getJSON(t, mailSink+"/api/v1/messages", &list)
	var ids []string
	for _, m := range list.Messages {
		if len(m.To) == 1 && m.To[0].Address == email && strings.Contains(m.Subject, subject) {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// mailCode는 Kratos courier가 SMTP로 보내 수신 서버가 받은 email의 메일 중 제목에 subject가, 본문에 text가 들어 있고 id가
// before에 없는 메일에서 6자리 코드를 읽는다. 그런 메일이 올 때까지 20초 기다리고, 둘 이상이면 실패한다.
func mailCode(t *testing.T, email, subject, text string, before []string) string {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		var codes []string
		for _, id := range mailIDs(t, email, subject) {
			if slices.Contains(before, id) {
				continue
			}
			var message struct{ Text string }
			getJSON(t, mailSink+"/api/v1/message/"+id, &message)
			if strings.Contains(message.Text, text) {
				codes = append(codes, regexp.MustCompile(`\b[0-9]{6}\b`).FindString(message.Text))
			}
		}
		require.LessOrEqual(t, len(codes), 1, "%s로 보낸 %q 메일 중 본문에 %q가 들어 있는 새 메일 수", email, subject, text)
		if len(codes) == 1 {
			require.NotEmpty(t, codes[0], "%s로 보낸 %q 메일에 6자리 코드가 없음", email, subject)
			return codes[0]
		}
	}
	require.Failf(t, "새 메일이 수신 서버에 없음", "%s로 보낸 %q 메일 중 본문에 %q가 들어 있는 메일", email, subject, text)
	return ""
}

// mailCount는 수신 서버가 받은 메일 중 수신자가 address인 메일 수다.
func mailCount(t *testing.T, address string) int {
	t.Helper()
	var list struct {
		Messages []struct {
			To []struct{ Address string }
		}
	}
	getJSON(t, mailSink+"/api/v1/messages", &list)
	n := 0
	for _, m := range list.Messages {
		for _, to := range m.To {
			if strings.EqualFold(to.Address, address) {
				n++
			}
		}
	}
	return n
}
