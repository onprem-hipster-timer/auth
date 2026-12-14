package inspect

import (
	"encoding/json/v2"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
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
			require.Equal(t, c.want, SameHandle("h@guest.invalid", read(t, layout.SettingsSubmitPath, c.contentType, c.body)))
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
			handle, ok := Handle(&session)
			require.Equal(t, c.handle, handle)
			require.Equal(t, c.ok, ok)
		})
	}
}
