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

	"github.com/onprem-hipster-timer/auth/internal/kratosapi"
	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/whoami"
)

func TestSameHandle(t *testing.T) {
	for _, c := range []struct {
		contentType, body string
		want              bool
	}{
		{jsonType, `{"traits":{"handle":"H@Guest.Invalid "}}`, true},
		{formType, "traits.handle=h%40guest.invalid", true},
		{formType, "traits.handle=h%40guest.invalid&traits.handle=h%40guest.invalid", false},
		{formType, "traits.handle=h%40guest.invalid&Traits.Handle=h%40guest.invalid", false},
		{jsonType, `{"traits":{"handle":"h@guest.invalid","HANDLE":"h@guest.invalid"}}`, false},
		{jsonType, `{"traits":{"handle":"h2@guest.invalid"}}`, false},
	} {
		t.Run(c.body+"는 "+strconv.FormatBool(c.want)+"를 반환한다", func(t *testing.T) {
			require.Equal(t, c.want, sameHandle("h@guest.invalid", c.contentType, []byte(c.body)))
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
		r := &request{method: http.MethodPost, submitPath: layout.SettingsSubmitPath, contentType: jsonType, sessionToken: "st"}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		resp, _, _ := rules.settingsRefusal(ctx, r, []byte(`{"method":"password","password":"New-Pass-123"}`))
		require.NotNil(t, resp)
		require.Equal(t, 502, resp.Status)
	})
}
