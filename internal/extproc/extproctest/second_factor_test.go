package extproctest

import (
	"net/http/httptest"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const (
	memberAAL2Session = `{"identity":{"id":"member-identity","schema_id":"default"},"authenticator_assurance_level":"aal2",` +
		`"authentication_methods":[{"method":"password"},{"method":"totp"}]}`
	recoveryAAL2Session = `{"identity":{"id":"member-identity","schema_id":"default"},"authenticator_assurance_level":"aal2",` +
		`"authentication_methods":[{"method":"code_recovery"},{"method":"lookup_secret"}]}`
	passwordAfterRecovery = `{"identity":{"id":"member-identity","schema_id":"default"},` +
		`"authentication_methods":[{"method":"code_recovery"},{"method":"totp"},{"method":"password"}]}`
	sessionAAL2Required = `{"error":{"id":"session_aal2_required","code":403}}`
)

// 2단계 인증 설정 제출 본문(로그인 화면이 보내는 것과 같은 꼴).
var secondFactorSettings = []string{
	`{"method":"totp","totp_code":"123456"}`,
	`{"method":"totp","totp_unlink":true}`,
	`{"method":"lookup_secret","lookup_secret_regenerate":true}`,
	`{"method":"lookup_secret","lookup_secret_confirm":true}`,
	`{"method":"lookup_secret","lookup_secret_disable":true}`,
	`{"method":"lookup_secret","lookup_secret_reveal":true}`,
}

// 2단계 인증 로그인 제출 본문.
var secondFactorLogins = []string{`{"method":"totp","totp_code":"123456"}`, `{"method":"lookup_secret","lookup_secret":"abcd1234"}`}

// newSecondFactorStreams는 kratos를 whoami로, sv를 siteverify로 쓰는 Server를 띄운다. on이면 2단계 인증 규칙을 켠다.
func newSecondFactorStreams(t *testing.T, kratos *fakeWhoami, sv *siteverify, on bool) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	httpServer := httptest.NewServer(kratos)
	t.Cleanup(httpServer.Close)
	server := &extproc.Server{Courier: &fakeCourier{}}
	server.Rules.Sessions = whoami.New(httpServer.URL)
	server.Rules.SecondFactor = on
	server.Rules.Guest = &policy.Guest{SchemaID: "guest"}
	server.Rules.Turnstile = newTurnstile(t, sv)
	return streams(t, server)
}

func TestProcessSecondFactorSettings(t *testing.T) {
	for _, body := range secondFactorSettings {
		t.Run("2단계 인증을 켜면 회원 세션의 "+body+" 제출은 토큰 없이 403 verification_failed, 토큰이 통과하면 넘긴다", func(t *testing.T) {
			kratos, sv := &fakeWhoami{sessions: map[string]string{"st": memberSession}}, &siteverify{}
			stream := newSecondFactorStreams(t, kratos, sv, true)
			assertVerificationFailed(t, sessionSubmit(t, stream, jsonType, body))
			assertForwarded(t, sessionSubmit(t, stream, jsonType, body, "x-turnstile-token", "t"))
			require.Len(t, sv.calls(), 1, "siteverify 요청")
		})
		t.Run("2단계 인증을 끄면 회원 세션의 "+body+" 제출은 whoami 없이 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos, sv := &fakeWhoami{sessions: map[string]string{"st": memberSession}}, &siteverify{}
			assertForbidden(t, sessionSubmit(t, newSecondFactorStreams(t, kratos, sv, false), jsonType, body, "x-turnstile-token", "t"))
			require.Empty(t, kratos.calls(), "whoami 요청")
			assertNoSiteverify(t, sv)
		})
	}
	t.Run("통과하지 못하는 토큰을 붙인 2단계 인증 설정 제출은 403 verification_failed로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": memberSession}}
		sv := &siteverify{body: `{"success":false}`}
		assertVerificationFailed(t, sessionSubmit(t, newSecondFactorStreams(t, kratos, sv, true), jsonType, secondFactorSettings[0],
			"x-turnstile-token", "t"))
	})
	for name, session := range map[string]string{"게스트 세션": guestSession, "게스트 복구 세션": guestRecoverySession} {
		t.Run(name+"의 2단계 인증 설정 제출은 토큰이 통과해도 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos, sv := &fakeWhoami{sessions: map[string]string{"st": session}}, &siteverify{}
			assertForbidden(t, sessionSubmit(t, newSecondFactorStreams(t, kratos, sv, true), jsonType, secondFactorSettings[0],
				"x-turnstile-token", "t"))
			assertNoSiteverify(t, sv)
		})
	}
	t.Run("whoami가 세션이 없다고 답하면 2단계 인증 설정 제출은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{}}
		assertForbidden(t, sessionSubmit(t, newSecondFactorStreams(t, kratos, &siteverify{}, true), jsonType, secondFactorSettings[0],
			"x-turnstile-token", "t"))
	})
	t.Run("whoami가 2단계 인증을 마치지 않은 세션이라고 답하면 2단계 인증 설정 제출은 403으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": sessionAAL2Required}, status: 403}
		assertForbidden(t, sessionSubmit(t, newSecondFactorStreams(t, kratos, &siteverify{}, true), jsonType, secondFactorSettings[0],
			"x-turnstile-token", "t"))
	})
	t.Run("2단계 인증 설정 제출에 정의하지 않은 필드가 있으면 400 undefined_field로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": memberSession}}
		resp := sessionSubmit(t, newSecondFactorStreams(t, kratos, &siteverify{}, true), jsonType,
			`{"method":"totp","totp_code":"123456","identity_id":"other"}`, "x-turnstile-token", "t")
		require.Equal(t, 400, int(resp.GetImmediateResponse().GetStatus().GetCode()), "응답 %v", resp)
		require.Contains(t, string(resp.GetImmediateResponse().GetBody()), `"undefined_field"`)
	})
}

func TestProcessSecondFactorPassword(t *testing.T) {
	t.Run("복구 코드 뒤에 2단계 인증을 마친 세션의 비밀번호 변경은 넘긴다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": recoveryAAL2Session}}
		assertPassed(t, sessionSubmit(t, newSecondFactorStreams(t, kratos, &siteverify{}, true), jsonType, passwordChange))
	})
	for name, session := range map[string]string{
		"비밀번호와 2단계 인증으로 로그인한 세션": memberAAL2Session,
		"복구 뒤 비밀번호로 다시 로그인한 세션":  passwordAfterRecovery,
		"2단계 인증을 마치지 않은 세션":      sessionAAL2Required,
	} {
		t.Run(name+"의 비밀번호 변경은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": session}}
			if session == sessionAAL2Required {
				kratos.status = 403
			}
			assertForbidden(t, sessionSubmit(t, newSecondFactorStreams(t, kratos, &siteverify{}, true), jsonType, passwordChange))
		})
	}
}

func TestProcessSecondFactorLogin(t *testing.T) {
	for _, body := range secondFactorLogins {
		t.Run("2단계 인증을 켜면 "+body+" 로그인 제출은 토큰 없이 403 verification_failed, 토큰이 통과하면 넘긴다", func(t *testing.T) {
			sv := &siteverify{}
			stream := newSecondFactorStreams(t, &fakeWhoami{}, sv, true)
			assertVerificationFailed(t, submitWith(t, stream(), "POST", loginPath, jsonType, body))
			assertForwarded(t, submitWith(t, stream(), "POST", loginPath, jsonType, body, "x-turnstile-token", "t"))
			require.Len(t, sv.calls(), 1, "siteverify 요청")
		})
		t.Run("2단계 인증을 끄면 "+body+" 로그인 제출은 토큰 없이 넘기고 siteverify를 부르지 않는다", func(t *testing.T) {
			sv := &siteverify{}
			assertForwarded(t, submitWith(t, newSecondFactorStreams(t, &fakeWhoami{}, sv, false)(), "POST", loginPath, jsonType, body))
			assertNoSiteverify(t, sv)
		})
	}
	t.Run("siteverify가 답하지 못하면 2단계 인증 로그인 제출은 503 verification_unavailable로 답한다", func(t *testing.T) {
		resp := submitWith(t, newSecondFactorStreams(t, &fakeWhoami{}, &siteverify{status: 500}, true)(), "POST", loginPath, jsonType,
			secondFactorLogins[0], "x-turnstile-token", "t")
		require.Equal(t, 503, int(resp.GetImmediateResponse().GetStatus().GetCode()), "응답 %v", resp)
		require.Contains(t, string(resp.GetImmediateResponse().GetBody()), `"verification_unavailable"`)
	})
	t.Run("2단계 인증을 켜도 비밀번호 로그인 제출은 토큰 없이 넘긴다", func(t *testing.T) {
		sv := &siteverify{}
		assertForwarded(t, submitWith(t, newSecondFactorStreams(t, &fakeWhoami{}, sv, true)(), "POST", loginPath, jsonType,
			`{"identifier":"member@example.com","method":"password","password":"p"}`))
		assertNoSiteverify(t, sv)
	})
}
