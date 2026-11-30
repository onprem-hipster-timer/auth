package policy

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

const (
	guestSession         = `{"identity":{"id":"guest-identity","schema_id":"guest","traits":{"handle":"h","name":"민수"}},"authentication_methods":[{"method":"password"}]}`
	guestRecoverySession = `{"identity":{"id":"guest-identity","schema_id":"guest"},"authentication_methods":[{"method":"code_recovery"}]}`
	memberSession        = `{"identity":{"id":"member-identity","schema_id":"default"},"authentication_methods":[{"method":"password"}]}`
	memberRecovery       = `{"identity":{"id":"member-identity","schema_id":"default"},"authentication_methods":[{"method":"code_recovery"}]}`
	guestRename          = `{"method":"profile","traits":{"handle":"h","name":"철수"}}`
)

// newGuestSettingsStreams는 kratos를 whoami로, sv를 siteverify로 쓰고 schemaID로 게스트 규칙을 켠 Server를 띄운다.
// schemaID가 비면 게스트 규칙을 끈다.
func newGuestSettingsStreams(t *testing.T, kratos *whoami, sv *siteverify, limiter *SubmitLimiter, schemaID string) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	httpServer := httptest.NewServer(kratos)
	t.Cleanup(httpServer.Close)
	server := &Server{Courier: &fakeCourier{}, Limiter: limiter, Sessions: NewSessionLookup(httpServer.URL)}
	if schemaID != "" {
		server.Guest = &Guest{SchemaID: schemaID, Turnstile: newTurnstile(t, sv, testSecret)}
	}
	return streams(t, server)
}

// sessionSubmit은 X-Session-Token st와 extra 헤더(이름, 값 쌍)를 붙여 설정 제출 하나를 보내고 그 답을 돌려준다.
func sessionSubmit(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, contentType, body string, extra ...string) *extprocv3.ProcessingResponse {
	t.Helper()
	return submitWith(t, stream(), "POST", settingsPath, contentType, body, append([]string{"x-session-token", "st"}, extra...)...)
}

func TestProcessGuestSettingsTurnstile(t *testing.T) {
	t.Run("게스트 세션의 profile 제출은 whoami를 물은 뒤 X-Turnstile-Token이 통과하면 넘긴다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
		if len(kratos.calls()) != 1 || len(sv.calls()) != 1 {
			t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
		}
	})
	t.Run("Cookie의 게스트 세션도 profile 제출을 토큰 없이 보내면 403 guest_verification_failed로 답하고, 토큰이 통과하면 넘긴다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"ory_kratos_session=g": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, nil, "guest")
		assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "cookie", "ory_kratos_session=g"))
		assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "cookie", "ory_kratos_session=g", "x-turnstile-token", "t"))
		if len(kratos.calls()) != 2 || len(sv.calls()) != 1 {
			t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
		}
	})
	t.Run("게스트 세션의 폼 profile 제출도 토큰 없이 보내면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		assertGuestVerificationFailed(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), formType, "method=profile&traits.handle=h&traits.name=%EC%B2%A0%EC%88%98"))
	})
	t.Run("게스트 세션의 profile 제출을 토큰 없이 보내면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertGuestVerificationFailed(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename))
		if len(sv.calls()) != 0 {
			t.Fatalf("siteverify %d번", len(sv.calls()))
		}
	})
	t.Run("siteverify가 답하지 못하면 게스트 세션의 profile 제출은 503으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		resp := sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{status: 500}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t")
		if resp.GetImmediateResponse().GetStatus().GetCode() != 503 || string(resp.GetImmediateResponse().GetBody()) != guestVerificationUnavailableJSON {
			t.Fatalf("응답: %v", resp)
		}
	})
}

func TestProcessGuestSettingsSession(t *testing.T) {
	forbidden := []struct{ name, session string }{
		{"identity id가 없는 게스트 세션", `{"identity":{"schema_id":"guest"},"authentication_methods":[{"method":"password"}]}`},
		{"identity id가 빈 게스트 세션", `{"identity":{"id":"","schema_id":"guest"}}`},
		{"회원 세션", memberSession},
		{"메일 복구한 회원 세션", memberRecovery},
		{"schema_id가 Guest인 세션", `{"identity":{"id":"i","schema_id":"Guest"}}`},
		{"schema_id가 수인 세션", `{"identity":{"id":"i","schema_id":1}}`},
		{"identity가 없는 세션", `{"schema_id":"guest","id":"i"}`},
	}
	for _, f := range forbidden {
		t.Run(f.name+"의 profile 제출은 siteverify를 부르지 않고 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos, sv := &whoami{sessions: map[string]string{"st": f.session}}, &siteverify{}
			assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
			if len(kratos.calls()) != 1 || len(sv.calls()) != 0 {
				t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
			}
		})
	}
	t.Run("whoami가 끝난 세션(401)으로 답하면 profile 제출은 403으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}, status: 401}
		assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
	})
	t.Run("X-Session-Token이 없는 profile 제출은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"": guestSession}}
		assertForbidden(t, submitWith(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")(), "POST", settingsPath, jsonType, guestRename, "x-turnstile-token", "t"))
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
	t.Run("Kratos에 닿지 않으면 profile 제출은 502로 답한다", func(t *testing.T) {
		httpServer := httptest.NewServer(http.NotFoundHandler())
		httpServer.Close()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Sessions: NewSessionLookup(httpServer.URL), Guest: &Guest{SchemaID: "guest", Turnstile: newTurnstile(t, &siteverify{}, testSecret)}})
		if resp := sessionSubmit(t, stream, jsonType, guestRename, "x-turnstile-token", "t"); resp.GetImmediateResponse().GetStatus().GetCode() != 502 {
			t.Fatalf("응답: %v", resp)
		}
	})
	t.Run("KRATOS_GUEST_SCHEMA_ID를 visitor로 두면 schema_id가 visitor인 세션만 게스트 세션으로 본다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession, "v": `{"identity":{"id":"v-identity","schema_id":"visitor","traits":{"handle":"h"}}}`}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "visitor")
		assertForbidden(t, sessionSubmit(t, stream, jsonType, guestRename, "x-turnstile-token", "t1"))
		assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "v", "x-turnstile-token", "t2"))
	})
}

func TestProcessGuestSettingsMethod(t *testing.T) {
	for _, body := range []string{`{"Method":"profile","traits":{"name":"철수"}}`, `{"method":"Profile","traits":{"name":"철수"}}`, `{"method":["profile"]}`} {
		t.Run("method가 profile 하나가 아닌 게스트 세션 제출 "+body+"은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
			kratos := &whoami{sessions: map[string]string{"st": guestSession}}
			assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
			if n := len(kratos.calls()); n != 0 {
				t.Fatalf("whoami %d번", n)
			}
		})
	}
	for _, body := range []string{passwordChange, `{"method":"oidc","link":"example"}`} {
		t.Run("비밀번호로 로그인한 게스트 세션의 "+body+" 제출은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos := &whoami{sessions: map[string]string{"st": guestSession}}
			assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
		})
	}
	t.Run("메일 복구한 게스트 세션의 비밀번호 변경도 토큰 없이 보내면 403 guest_verification_failed로 답하고, 통과한 토큰이면 넘긴다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestRecoverySession}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")
		assertGuestVerificationFailed(t, sessionSubmit(t, stream, jsonType, passwordChange))
		assertForwarded(t, sessionSubmit(t, stream, jsonType, passwordChange, "x-turnstile-token", "t"))
	})
	t.Run("게스트 규칙을 켜도 메일 복구한 회원 세션의 비밀번호 변경은 siteverify를 부르지 않고 넘긴다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": memberRecovery}}, &siteverify{}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, passwordChange))
		if n := len(sv.calls()); n != 0 {
			t.Fatalf("siteverify %d번", n)
		}
	})
	t.Run("게스트 규칙이 꺼져 있으면 게스트 세션의 profile 제출은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, nil, nil, ""), jsonType, guestRename, "x-turnstile-token", "t"))
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
	t.Run("게스트 규칙이 꺼져 있으면 메일 복구한 게스트 세션의 비밀번호 변경은 토큰 없이 넘긴다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestRecoverySession}}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, nil, nil, ""), jsonType, passwordChange))
	})
}

func TestProcessGuestSettingsRuleOrder(t *testing.T) {
	t.Run("쿼리 문자열에 값을 둔 게스트 세션의 설정 제출은 whoami도 siteverify도 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertUnreadableBody(t, submitWith(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest")(), "POST", settingsPath+"&traits.name=x", jsonType, `{"method":"profile"}`,
			"x-session-token", "st", "x-turnstile-token", "t"))
		if len(kratos.calls()) != 0 || len(sv.calls()) != 0 {
			t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
		}
	})
	t.Run("값을 쿼리 문자열에 둔 설정 GET은 토큰이 있어도 siteverify를 부르지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		resp := exchange(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest")(), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", "GET", ":path", settingsPath+"&method=profile&traits.name=x", "x-session-token", "st", "x-turnstile-token", "t"),
			EndOfStream: true,
		}}})
		assertUnreadableBody(t, resp)
		if len(kratos.calls()) != 0 || len(sv.calls()) != 0 {
			t.Fatalf("whoami %d번, siteverify %d번", len(kratos.calls()), len(sv.calls()))
		}
	})
	t.Run("본문의 표현 규칙에 걸리는 게스트 세션의 profile 제출은 whoami를 묻지 않고 400으로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		assertUnreadableBody(t, submitWith(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")(), "POST", settingsPath, jsonType,
			`{"method":"profile","traits.name":"x"}`, "x-session-token", "st", "x-turnstile-token", "t"))
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
	t.Run("같은 게스트 identity의 profile 제출은 10번까지 Turnstile을 확인하고 11번째는 siteverify를 부르지 않고 한도 10의 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos, sv := &whoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, l, "guest")
		for i := range 10 {
			assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t"+strconv.Itoa(i)))
		}
		resp := submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t10")
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || header(headerMapOf(resp), "x-ratelimit-limit") != "10" || len(sv.calls()) != 10 {
			t.Fatalf("11번째: %v, siteverify %d번", resp, len(sv.calls()))
		}
	})
	t.Run("Turnstile로 거절한 profile 제출도 identity로 세어 10번 거절한 뒤 11번째는 429로 답한다", func(t *testing.T) {
		l, _ := newTestLimiter()
		kratos := &whoami{sessions: map[string]string{"st": guestSession}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, l, "guest")
		for range 10 {
			assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st"))
		}
		if resp := submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "st", "x-turnstile-token", "t"); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("11번째: %v", resp)
		}
	})
}
