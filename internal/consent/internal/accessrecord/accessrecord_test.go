package accessrecord_test

import (
	"bytes"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent/internal/accessrecord"
)

// atPattern은 기록 줄의 at 값이다.
var atPattern = regexp.MustCompile(`"at":"([^"]*)"`)

// recorded는 buf에 쓴 한 줄에서 at 값을 AT로 바꾼 줄이다. at은 before 이후, 지금 이전의 UTC RFC 3339 시각이어야 한다.
func recorded(t *testing.T, buf *bytes.Buffer, before time.Time) string {
	t.Helper()
	line := buf.String()
	require.Regexp(t, `^[^\n]*\n$`, line, "한 줄")
	m := atPattern.FindStringSubmatch(line)
	require.Len(t, m, 2, "at: %s", line)
	at, err := time.Parse(time.RFC3339, m[1])
	require.NoError(t, err)
	require.Equal(t, time.UTC, at.Location(), "at: %s", m[1])
	require.False(t, at.Before(before.Truncate(time.Second)), "at: %s", m[1])
	require.False(t, at.After(time.Now()), "at: %s", m[1])
	return atPattern.ReplaceAllString(line, `"at":"AT"`)
}

func TestApproved(t *testing.T) {
	t.Run("승인한 계정, 주소, 시각, 클라이언트, 준 scope를 JSON 한 줄로 쓴다", func(t *testing.T) {
		var buf bytes.Buffer
		before := time.Now()
		accessrecord.Approved(&buf, "identity-1", "203.0.113.7", "client-1", []string{"openid", "offline_access"})
		require.Equal(t, `{"audit":"account_access","event":"client_approved","identity_id":"identity-1","ip":"203.0.113.7",`+
			`"at":"AT","client_id":"client-1","scope":["openid","offline_access"]}`+"\n", recorded(t, &buf, before))
	})
	t.Run("주소가 없으면 ip를 null로 쓴다", func(t *testing.T) {
		var buf bytes.Buffer
		accessrecord.Approved(&buf, "identity-1", "", "client-1", []string{"openid"})
		require.Contains(t, recorded(t, &buf, time.Now().Add(-time.Second)), `"ip":null,`)
	})
	t.Run("준 scope가 없으면 빈 목록으로 쓴다", func(t *testing.T) {
		var buf bytes.Buffer
		accessrecord.Approved(&buf, "identity-1", "203.0.113.7", "client-1", nil)
		require.Contains(t, recorded(t, &buf, time.Now().Add(-time.Second)), `"scope":[]}`)
	})
}

func TestRevoked(t *testing.T) {
	t.Run("철회한 계정, 주소, 시각, 클라이언트를 scope 없이 JSON 한 줄로 쓴다", func(t *testing.T) {
		var buf bytes.Buffer
		before := time.Now()
		accessrecord.Revoked(&buf, "identity-1", "2001:db8::7", "client-1")
		require.Equal(t, `{"audit":"account_access","event":"client_revoked","identity_id":"identity-1","ip":"2001:db8::7",`+
			`"at":"AT","client_id":"client-1"}`+"\n", recorded(t, &buf, before))
	})
}

// failingWriter는 쓰기마다 실패하는 출력이다.
type failingWriter struct{ calls int }

func (w *failingWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, errors.New("쓸 수 없음")
}

func TestWriteFailure(t *testing.T) {
	t.Run("출력에 쓰지 못해도 한 번만 시도하고 돌아온다", func(t *testing.T) {
		w := &failingWriter{}
		accessrecord.Approved(w, "identity-1", "203.0.113.7", "client-1", []string{"openid"})
		accessrecord.Revoked(w, "identity-1", "203.0.113.7", "client-1")
		require.Equal(t, 2, w.calls)
	})
	t.Run("출력이 없으면 쓰지 않고 돌아온다", func(t *testing.T) {
		require.NotPanics(t, func() {
			accessrecord.Approved(nil, "identity-1", "203.0.113.7", "client-1", []string{"openid"})
			accessrecord.Revoked(nil, "identity-1", "203.0.113.7", "client-1")
		})
	})
}
