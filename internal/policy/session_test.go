package policy

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/layout"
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
			if got := sameHandle("h@guest.invalid", c.contentType, []byte(c.body)); got != c.want {
				t.Fatalf("sameHandle = %v", got)
			}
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
			var session any
			_ = json.Unmarshal([]byte(c.session), &session)
			if handle, ok := sessionHandle(session); handle != c.handle || ok != c.ok {
				t.Fatalf("handle %q, ok %v", handle, ok)
			}
		})
	}
}

func TestSettingsRefusal(t *testing.T) {
	t.Run("whoami가 기다리는 시간 상한을 넘으면 502로 답한다", func(t *testing.T) {
		kratos := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(500 * time.Millisecond) }))
		t.Cleanup(kratos.Close)
		lookup := NewSessionLookup(kratos.URL)
		lookup.client.Timeout = 100 * time.Millisecond
		s := &Server{Sessions: lookup}
		r := &request{method: http.MethodPost, submitPath: layout.SettingsSubmitPath, contentType: jsonType, sessionToken: "st"}
		if resp, _, _ := s.settingsRefusal(t.Context(), r, []byte(`{"method":"password","password":"New-Pass-123"}`)); resp.GetImmediateResponse().GetStatus().GetCode() != 502 {
			t.Fatalf("응답: %v", resp)
		}
	})
}

func TestNewSessionLookup(t *testing.T) {
	t.Run("whoami는 연결 3초·응답 헤더 15초, 합쳐 18초까지 기다린다", func(t *testing.T) {
		lookup := NewSessionLookup("http://127.0.0.1:4433")
		transport := lookup.client.Transport.(*http.Transport)
		if lookup.client.Timeout != 18*time.Second || transport.ResponseHeaderTimeout != 15*time.Second || lookup.url != "http://127.0.0.1:4433/sessions/whoami" {
			t.Fatalf("상한: %s, %s, %s", lookup.client.Timeout, transport.ResponseHeaderTimeout, lookup.url)
		}
	})
}
