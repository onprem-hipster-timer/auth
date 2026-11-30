package extproctest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
	"github.com/onprem-hipster-timer/auth/internal/policy"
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
func newGuestSettingsStreams(t *testing.T, kratos *fakeWhoami, sv *siteverify, limiter *policy.Rules, schemaID string) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	httpServer := httptest.NewServer(kratos)
	t.Cleanup(httpServer.Close)
	server := &extproc.Server{Courier: &fakeCourier{}}
	if limiter != nil {
		server.Rules = *limiter
	}
	server.Rules.Sessions = whoami.New(httpServer.URL)
	if schemaID != "" {
		server.Rules.Guest = &policy.Guest{SchemaID: schemaID, Turnstile: newTurnstile(t, sv, testSecret)}
	}
	return streams(t, server)
}

// sessionSubmit은 X-Session-Token st와 extra 헤더(이름, 값 쌍)를 붙여 설정 제출 하나를 보내고 그 답을 돌려준다.
func sessionSubmit(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, contentType, body string, extra ...string) *extprocv3.ProcessingResponse {
	t.Helper()
	return submitWith(t, stream(), "POST", settingsPath, contentType, body, append([]string{"x-session-token", "st"}, extra...)...)
}

func assertHandleImmutable(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, policy.Response{Status: http.StatusForbidden, Body: `{"error":{"id":"guest_handle_immutable","code":403,` +
		`"status":"Forbidden","reason":"게스트 계정의 handle은 변경할 수 없습니다."}}`})
}

func TestProcessGuestSettingsTurnstile(t *testing.T) {
	t.Run("게스트 세션의 profile 제출은 whoami를 물은 뒤 X-Turnstile-Token이 통과하면 넘긴다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
		require.Len(t, kratos.calls(), 1, "whoami 요청")
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
	t.Run("Cookie의 게스트 세션도 profile 제출을 토큰 없이 보내면 403 guest_verification_failed로 답하고, 토큰이 통과하면 넘긴다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"ory_kratos_session=g": guestSession}}, &siteverify{}
		stream := newGuestSettingsStreams(t, kratos, sv, nil, "guest")
		assertGuestVerificationFailed(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "cookie", "ory_kratos_session=g"))
		assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "cookie", "ory_kratos_session=g", "x-turnstile-token", "t"))
		require.Len(t, kratos.calls(), 2, "whoami 요청")
		require.Len(t, sv.calls(), 1, "siteverify 요청")
	})
	t.Run("게스트 세션의 폼 profile 제출도 토큰 없이 보내면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		assertGuestVerificationFailed(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), formType, "method=profile&traits.handle=h&traits.name=%EC%B2%A0%EC%88%98"))
	})
	t.Run("게스트 세션의 profile 제출을 토큰 없이 보내면 403 guest_verification_failed로 답한다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": guestSession}}, &siteverify{}
		assertGuestVerificationFailed(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename))
		require.Empty(t, sv.calls(), "siteverify 요청")
	})
	t.Run("siteverify가 답하지 못하면 게스트 세션의 profile 제출은 503으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		resp := sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{status: 500}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t")
		require.Equal(t, 503, int(resp.GetImmediateResponse().GetStatus().GetCode()), "응답 %v", resp)
		require.Equal(t, `{"error":{"id":"guest_verification_unavailable","code":503,`+
			`"status":"Service Unavailable","reason":"확인 서비스에 연결할 수 없습니다."}}`, string(resp.GetImmediateResponse().GetBody()))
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
			kratos, sv := &fakeWhoami{sessions: map[string]string{"st": f.session}}, &siteverify{}
			assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
			require.Len(t, kratos.calls(), 1, "whoami 요청")
			require.Empty(t, sv.calls(), "siteverify 요청")
		})
	}
	t.Run("whoami가 끝난 세션(401)으로 답하면 profile 제출은 403으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}, status: 401}
		assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, guestRename, "x-turnstile-token", "t"))
	})
	t.Run("X-Session-Token이 없는 profile 제출은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"": guestSession}}
		assertForbidden(t, submitWith(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")(), "POST", settingsPath, jsonType, guestRename, "x-turnstile-token", "t"))
		require.Empty(t, kratos.calls(), "whoami 요청")
	})
	t.Run("Kratos에 닿지 않으면 profile 제출은 502로 답한다", func(t *testing.T) {
		httpServer := httptest.NewServer(http.NotFoundHandler())
		httpServer.Close()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Sessions: whoami.New(httpServer.URL), Guest: &policy.Guest{SchemaID: "guest", Turnstile: newTurnstile(t, &siteverify{}, testSecret)}}})
		resp := sessionSubmit(t, stream, jsonType, guestRename, "x-turnstile-token", "t")
		require.Equal(t, 502, int(resp.GetImmediateResponse().GetStatus().GetCode()), "응답: %v", resp)
	})
	t.Run("KRATOS_GUEST_SCHEMA_ID를 visitor로 두면 schema_id가 visitor인 세션만 게스트 세션으로 본다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession, "v": `{"identity":{"id":"v-identity","schema_id":"visitor","traits":{"handle":"h"}}}`}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "visitor")
		assertForbidden(t, sessionSubmit(t, stream, jsonType, guestRename, "x-turnstile-token", "t1"))
		assertForwarded(t, submitWith(t, stream(), "POST", settingsPath, jsonType, guestRename, "x-session-token", "v", "x-turnstile-token", "t2"))
	})
}

func TestProcessGuestSettingsMethod(t *testing.T) {
	t.Run("게스트 세션의 Method 키 profile 제출은 profile 제출로 보고 handle이 없어 whoami를 물은 뒤 403 guest_handle_immutable로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		assertHandleImmutable(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, `{"Method":"profile","traits":{"name":"철수"}}`, "x-turnstile-token", "t"))
		require.Len(t, kratos.calls(), 1, "whoami 요청")
	})
	for _, body := range []string{`{"method":"Profile","traits":{"name":"철수"}}`, `{"method":["profile"]}`} {
		t.Run("method가 profile 하나가 아닌 게스트 세션 제출 "+body+"은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
			assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
			require.Empty(t, kratos.calls(), "whoami 요청")
		})
	}
	for _, body := range []string{passwordChange, `{"method":"oidc","link":"example"}`} {
		t.Run("비밀번호로 로그인한 게스트 세션의 "+body+" 제출은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
			assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest"), jsonType, body, "x-turnstile-token", "t"))
		})
	}
	t.Run("메일 복구한 게스트 세션의 비밀번호 변경도 토큰 없이 보내면 403 guest_verification_failed로 답하고, 통과한 토큰이면 넘긴다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestRecoverySession}}
		stream := newGuestSettingsStreams(t, kratos, &siteverify{}, nil, "guest")
		assertGuestVerificationFailed(t, sessionSubmit(t, stream, jsonType, passwordChange))
		assertForwarded(t, sessionSubmit(t, stream, jsonType, passwordChange, "x-turnstile-token", "t"))
	})
	t.Run("게스트 규칙을 켜도 메일 복구한 회원 세션의 비밀번호 변경은 siteverify를 부르지 않고 넘긴다", func(t *testing.T) {
		kratos, sv := &fakeWhoami{sessions: map[string]string{"st": memberRecovery}}, &siteverify{}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, sv, nil, "guest"), jsonType, passwordChange))
		assertNoSiteverify(t, sv)
	})
	t.Run("게스트 규칙이 꺼져 있으면 게스트 세션의 profile 제출은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestSession}}
		assertForbidden(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, nil, nil, ""), jsonType, guestRename, "x-turnstile-token", "t"))
		require.Empty(t, kratos.calls(), "whoami 요청")
	})
	t.Run("게스트 규칙이 꺼져 있으면 메일 복구한 게스트 세션의 비밀번호 변경은 토큰 없이 넘긴다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": guestRecoverySession}}
		assertForwarded(t, sessionSubmit(t, newGuestSettingsStreams(t, kratos, nil, nil, ""), jsonType, passwordChange))
	})
}
