package policy

import (
	"encoding/json/v2"
	"strconv"
	"testing"
)

func TestProcessGuestSettingsHandle(t *testing.T) {
	for _, c := range []struct{ name, contentType, body string }{
		{"JSON", jsonType, `{"method":"profile","traits":{"handle":"h","name":"철수"}}`},
		{"폼", formType, "method=profile&traits.handle=h&traits.name=%EC%B2%A0%EC%88%98"},
		{"대문자 handle", jsonType, `{"method":"profile","traits":{"handle":"H","name":"철수"}}`},
		{"앞뒤 공백이 있는 handle", jsonType, `{"method":"profile","traits":{"handle":" h\t","name":"철수"}}`},
		{"폼의 대문자 키", formType, "method=profile&Traits.Handle=h&traits.name=x"},
	} {
		t.Run("게스트 세션이 "+c.name+"로 같은 handle을 보내면 이름 변경을 전달한다", func(t *testing.T) {
			kratos := &whoami{sessions: map[string]string{"st": guestSession}}
			assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), c.contentType, c.body, "x-turnstile-token", "t"))
		})
	}
	for _, c := range []struct{ name, contentType, body string }{
		{"게스트 도메인의 다른 handle", jsonType, `{"method":"profile","traits":{"handle":"other@guest.invalid","name":"철수"}}`},
		{"다른 도메인의 handle", jsonType, `{"method":"profile","traits":{"handle":"h@example.com","name":"철수"}}`},
		{"폼의 다른 handle", formType, "method=profile&traits.handle=other%40guest.invalid&traits.name=x"},
		{"handle이 없는 traits", jsonType, `{"method":"profile","traits":{"name":"철수"}}`},
		{"traits가 없는 본문", jsonType, `{"method":"profile"}`},
		{"문자열이 아닌 handle", jsonType, `{"method":"profile","traits":{"handle":["h"],"name":"철수"}}`},
		{"null handle", jsonType, `{"method":"profile","traits":{"handle":null,"name":"철수"}}`},
		{"폼의 handle이 없는 본문", formType, "method=profile&traits.name=x"},
	} {
		t.Run("게스트 세션이 "+c.name+"을 보내면 siteverify를 호출하지 않고 403 guest_handle_immutable로 응답한다", func(t *testing.T) {
			kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
			assertHandleImmutable(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), c.contentType, c.body, "x-turnstile-token", "t"))
			if len(kratos.calls()) != 1 || len(sv.calls()) != 0 {
				t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
			}
		})
	}
}

func TestProcessGuestSettingsHandleOrder(t *testing.T) {
	for _, body := range []string{
		`{"method":"profile","traits":{"handle":"h","Handle":"other@guest.invalid","name":"x"}}`,
	} {
		t.Run("handle이 중복된 게스트 세션의 제출 "+body+"은 whoami를 호출하지 않고 400으로 응답한다", func(t *testing.T) {
			kratos := &whoami{sessions: map[string]string{"st": guestSession}}
			assertUnreadableBody(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
			if len(kratos.calls()) != 0 {
				t.Fatalf("whoami %d번", len(kratos.calls()))
			}
		})
	}
	t.Run("handle이 없는 게스트 세션의 profile 제출은 403 settings_require_email_recovery로 응답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": `{"identity":{"id":"g","schema_id":"guest","traits":{"name":"민수"}}}`}}
		assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
	})
	t.Run("게스트 규칙을 켜도 메일 복구한 회원 세션의 비밀번호 변경은 handle을 검사하지 않고 전달한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": memberRecovery}}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, passwordChange))
	})
	t.Run("handle 변경을 거부한 제출은 identity별로 집계하지 않아 15번 거부한 뒤에도 같은 handle의 제출을 전달한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, l, "guest")
		for i := range 15 {
			assertHandleImmutable(t, sessionSubmit(t, stream, jsonType, `{"method":"profile","traits":{"handle":"x`+strconv.Itoa(i)+`@guest.invalid","name":"x"}}`, "x-turnstile-token", "r"+strconv.Itoa(i)))
		}
		assertForwarded(t, sessionSubmit(t, stream, jsonType, guestRename, "x-turnstile-token", "ok"))
		if len(sv.calls()) != 1 {
			t.Fatalf("siteverify %d번", len(sv.calls()))
		}
	})
}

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
