package policy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// read는 제출 경로 path의 본문 body를 읽은 제출이다. 읽지 못하면 테스트가 실패한다.
func read(t *testing.T, path, contentType, body string) *submission.Submission {
	t.Helper()
	sub, err := submission.Read(path, contentType, []byte(body))
	require.NoError(t, err, "%s %q", path, body)
	return sub
}

func TestSettingsRefusal(t *testing.T) {
	t.Run("whoami가 기다리는 시간 상한을 넘으면 502로 답한다", func(t *testing.T) {
		kratos := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(500 * time.Millisecond) }))
		t.Cleanup(kratos.Close)
		rules := &Rules{Sessions: whoami.New(kratos.URL)}
		sub := read(t, layout.SettingsSubmitPath, jsonType, `{"method":"password","password":"New-Pass-123"}`)
		r := &request{method: http.MethodPost, submitPath: layout.SettingsSubmitPath, contentType: jsonType, sessionToken: "st", submission: sub}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		resp, _ := rules.settingsRefusal(ctx, r)
		require.NotNil(t, resp)
		require.Equal(t, 502, resp.Status)
	})
}
