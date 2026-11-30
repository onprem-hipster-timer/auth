package policy

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

func TestSameHandle(t *testing.T) {
	for _, c := range []struct {
		contentType, body string
		want              bool
	}{
		{jsonType, `{"method":"profile","traits":{"handle":"H@Guest.Invalid "}}`, true},
		{jsonType, `{"method":"profile","traits":{"HANDLE":"h@guest.invalid"}}`, true},
		{formType, "method=profile&traits.handle=h%40guest.invalid", true},
		{formType, "method=profile&Traits.Handle=h%40guest.invalid", true},
		{jsonType, `{"method":"profile","traits":{"handle":"h2@guest.invalid"}}`, false},
		{jsonType, `{"method":"profile","traits":{"handle":1}}`, false},
		{jsonType, `{"method":"profile","traits":{"name":"민수"}}`, false},
	} {
		t.Run(c.body+"는 "+strconv.FormatBool(c.want)+"를 반환한다", func(t *testing.T) {
			require.Equal(t, c.want, sameHandle("h@guest.invalid", read(t, layout.SettingsSubmitPath, c.contentType, c.body)))
		})
	}
	for _, c := range []struct{ contentType, body string }{
		{formType, "method=profile&traits.handle=h%40guest.invalid&traits.handle=h%40guest.invalid"},
		{formType, "method=profile&traits.handle=h%40guest.invalid&Traits.Handle=h%40guest.invalid"},
		{jsonType, `{"method":"profile","traits":{"handle":"h@guest.invalid","HANDLE":"h@guest.invalid"}}`},
	} {
		t.Run(c.body+"는 handle이 겹쳐 읽을 수 없다", func(t *testing.T) {
			_, err := submission.Read(layout.SettingsSubmitPath, c.contentType, []byte(c.body))
			require.ErrorIs(t, err, submission.ErrUnreadable)
		})
	}
}

func TestSessionHandle(t *testing.T) {
	for _, c := range []struct {
		session string
		handle  string
		ok      bool
	}{
		{`{"identity":{"traits":{"handle":"h@guest.invalid"}}}`, "h@guest.invalid", true},
		{`{"identity":{"traits":{"name":"민수"}}}`, "", false},
		{`{"identity":{"traits":{"handle":1}}}`, "", false},
		{`{"identity":{}}`, "", false},
	} {
		t.Run(c.session+"의 handle은 "+c.handle+"이다", func(t *testing.T) {
			var session kratosapi.Session
			require.NoError(t, json.Unmarshal([]byte(c.session), &session))
			handle, ok := sessionHandle(&session)
			require.Equal(t, c.handle, handle)
			require.Equal(t, c.ok, ok)
		})
	}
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
		resp, _, _ := rules.settingsRefusal(ctx, r)
		require.NotNil(t, resp)
		require.Equal(t, 502, resp.Status)
	})
}
