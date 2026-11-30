package extproctest

import (
	"strconv"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"
)

func TestProcessGuestSettingsRuleOrder(t *testing.T) {
	t.Run("쿼리 문자열에 값을 둔 게스트 세션의 설정 제출은 whoami도 siteverify도 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertUnreadableBody(t, submitWith(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest")(), "POST", settingsPath+"&traits.name=x", jsonType, `{"method":"profile"}`,
			"x-session-token", "st", "x-turnstile-token", "t"))
		require.Empty(t, kratos.calls(), "whoami 요청")
		require.Empty(t, sv.calls(), "siteverify 요청")
	})
	t.Run("값을 쿼리 문자열에 둔 설정 GET은 토큰이 있어도 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		resp := exchange(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest")(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", "GET", ":path", settingsPath+"&method=profile&traits.name=x", "x-session-token", "st", "x-turnstile-token", "t"),
			EndOfStream: true,
		}}})
		assertUnreadableBody(t, resp)
		require.Empty(t, kratos.calls(), "whoami 요청")
		require.Empty(t, sv.calls(), "siteverify 요청")
	})
	t.Run("본문의 표현 규칙에 걸리는 게스트 세션의 profile 제출은 whoami를 묻지 않고 400으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		assertUnreadableBody(t, submitWith(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")(), "POST", settingsPath, jsonType,
			`{"method":"profile","traits.name":"x"}`, "x-session-token", "st", "x-turnstile-token", "t"))
		require.Empty(t, kratos.calls(), "whoami 요청")
	})
	t.Run("같은 게스트 identity의 profile 제출은 10번까지 Turnstile을 확인하고 11번째는 siteverify를 부르지 않고 한도 10의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, l, "guest")
		for i := range 10 {
			assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t"+strconv.Itoa(i)))
		}
		resp := submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t10")
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "11번째: %v", resp)
		require.Equal(t, "10", rateLimitLimit(resp), "11번째: %v", resp)
		require.Len(t, sv.calls(), 10, "siteverify 요청")
	})
	t.Run("Turnstile로 거절한 profile 제출도 identity로 세어 10번 거절한 뒤 11번째는 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, l, "guest")
		for range 10 {
			assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st"))
		}
		resp := submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t")
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "11번째: %v", resp)
	})
}

func TestProcessGuestSettingsHandle(t *testing.T) {
	for _, c := range []struct{ name, contentType, body string }{
		{"JSON", jsonType, `{"method":"profile","traits":{"handle":"h","name":"철수"}}`},
		{"폼", formType, "method=profile&traits.handle=h&traits.name=%EC%B2%A0%EC%88%98"},
		{"대문자 handle", jsonType, `{"method":"profile","traits":{"handle":"H","name":"철수"}}`},
		{"앞뒤 공백이 있는 handle", jsonType, `{"method":"profile","traits":{"handle":" h\t","name":"철수"}}`},
		{"폼의 대문자 키", formType, "method=profile&Traits.Handle=h&traits.name=x"},
	} {
		t.Run("게스트 세션이 "+c.name+"로 같은 handle을 보내면 이름 변경을 전달한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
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
			kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
			assertHandleImmutable(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), c.contentType, c.body, "x-turnstile-token", "t"))
			require.Len(t, kratos.calls(), 1, "whoami 요청")
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
}

func TestProcessGuestSettingsHandleOrder(t *testing.T) {
	for _, body := range []string{
		`{"method":"profile","traits":{"handle":"h","Handle":"other@guest.invalid","name":"x"}}`,
	} {
		t.Run("handle이 중복된 게스트 세션의 제출 "+body+"은 whoami를 호출하지 않고 400으로 응답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
			assertUnreadableBody(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
			require.Empty(t, kratos.calls())
		})
	}
	t.Run("handle이 없는 게스트 세션의 profile 제출은 403 settings_require_email_recovery로 응답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": `{"identity":{"id":"g","schema_id":"guest","traits":{"name":"민수"}}}`}}
		assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
	})
	t.Run("게스트 규칙을 켜도 메일 복구한 회원 세션의 비밀번호 변경은 handle을 검사하지 않고 전달한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": memberRecovery}}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, passwordChange))
	})
	t.Run("handle 변경을 거부한 제출은 identity별로 집계하지 않아 15번 거부한 뒤에도 같은 handle의 제출을 전달한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, l, "guest")
		for i := range 15 {
			assertHandleImmutable(t, sessionSubmit(t, stream, jsonType, `{"method":"profile","traits":{"handle":"x`+strconv.Itoa(i)+`@guest.invalid","name":"x"}}`, "x-turnstile-token", "r"+strconv.Itoa(i)))
		}
		assertForwarded(t, sessionSubmit(t, stream, jsonType, guestRename, "x-turnstile-token", "ok"))
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
}
