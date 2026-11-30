package extproctest

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
	"github.com/onprem-hipster-timer/auth/internal/whoami"
)

const (
	recoverySession          = `{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"code_recovery"}]}`
	passwordSession          = `{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"password"}]}`
	refreshedRecoverySession = `{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"code_recovery"},{"method":"password"}]}`
	passwordChange           = `{"method":"password","password":"New-Pass-123"}`
)

// newSettingsServer는 whoami를 Kratos로 쓰는 Server를 띄워 스트림을 여는 함수를 돌려준다.
func newSettingsServer(t *testing.T, kratos *fakeWhoami, limiter *policy.Rules) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	httpServer := httptest.NewServer(kratos)
	t.Cleanup(httpServer.Close)
	server := &extproc.Server{Courier: &fakeCourier{}}
	if limiter != nil {
		server.Rules = *limiter
	}
	server.Rules.Sessions = whoami.New(httpServer.URL)
	return streams(t, server)
}

// settingsSubmit은 token과 함께 설정 제출 하나를 보내고 그 답을 돌려준다.
func settingsSubmit(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, contentType, token, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	req := &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(
			":method", method, ":path", path, "content-type", contentType, "x-session-token", token,
			"authorization", "Bearer other", "x-forwarded-for", "203.0.113.1",
		)}},
		Attributes: sourceAddress("127.0.0.1:40000"),
	}
	resp := exchange(t, stream, req)
	if resp.GetRequestHeaders() == nil {
		return resp
	}
	return exchange(t, stream, requestBody(body))
}

func assertForbidden(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, policy.Response{Status: http.StatusForbidden, Body: `{"error":{"id":"settings_require_email_recovery",` +
		`"code":403,"status":"Forbidden","reason":"비밀번호는 메일로 받은 코드로 본인 확인을 마친 뒤에만 바꿀 수 있습니다."}}`})
}

// assertRefusedBeforeWhoami는 sessions로 응답하는 whoami에 X-Session-Token token과 body의 설정 제출을 보내면 whoami를
// 호출하지 않고 403으로 응답하는지 검사한다.
func assertRefusedBeforeWhoami(t *testing.T, sessions map[string]string, token, body string) {
	t.Helper()
	kratos := &fakeWhoami{sessions: sessions}
	assertForbidden(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, token, body))
	if n := len(kratos.calls()); n != 0 {
		t.Fatalf("whoami %d번", n)
	}
}

func assertPassed(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	if resp.GetRequestBody() == nil || resp.GetRequestBody().GetResponse().GetBodyMutation() != nil {
		t.Fatalf("넘기지 않음: %v", resp)
	}
}

const settingsPath = "/identity/self-service/settings?flow=a"

func TestProcessSettingsMethod(t *testing.T) {
	t.Run("메일 복구 세션의 JSON 비밀번호 변경은 X-Session-Token과 Accept로 whoami를 물은 뒤 넘긴다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": recoverySession}}
		assertPassed(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, "st", passwordChange))
		calls := kratos.calls()
		if len(calls) != 1 || calls[0].Method != "GET" || calls[0].URL.Path != "/sessions/whoami" ||
			calls[0].Header.Get("X-Session-Token") != "st" || calls[0].Header.Get("Accept") != "application/json" || calls[0].Header.Get("Authorization") != "" {
			t.Fatalf("whoami 요청: %+v", calls)
		}
	})
	t.Run("메일 복구 세션의 폼 비밀번호 변경은 넘긴다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": recoverySession}}
		assertPassed(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "PUT", settingsPath, formType, "st", "method=password&password=New-Pass-123"))
	})
	for name, session := range map[string]string{"비밀번호 로그인 세션": passwordSession, "복구한 뒤 비밀번호로 다시 인증한 세션": refreshedRecoverySession} {
		t.Run(name+"의 비밀번호 변경은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": session}}
			assertForbidden(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, "st", passwordChange))
		})
	}
	otherMethods := []string{
		`{"method":"profile","traits":{"email":"other@example.com"}}`,
		`{"method":"oidc","link":"example"}`,
		`{"method":"oidc","unlink":"example"}`,
		`{"method":"totp","totp_code":"123456"}`,
		`{"password":"no-method"}`,
		`{"Method":"password","password":"x"}`,
		`{"method":["password"]}`,
	}
	for _, body := range otherMethods {
		t.Run("메일 복구 세션이어도 "+body+" 제출은 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
			assertRefusedBeforeWhoami(t, map[string]string{"st": recoverySession}, "st", body)
		})
	}
}

func TestProcessSettingsToken(t *testing.T) {
	t.Run("폼 method가 두 번 오면 본문의 표현 규칙으로 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": recoverySession}}
		assertUnreadableBody(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, formType, "st", "method=password&method=password"))
	})
	t.Run("X-Session-Token이 비면 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		assertRefusedBeforeWhoami(t, map[string]string{"": recoverySession}, "", passwordChange)
	})
	t.Run("X-Session-Token 헤더가 없으면 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"": recoverySession}}
		stream := newSettingsServer(t, kratos, nil)()
		exchange(t, stream, requestHeaders("POST", settingsPath, jsonType, false))
		assertForbidden(t, exchange(t, stream, requestBody(passwordChange)))
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
}

func TestProcessSettingsCookie(t *testing.T) {
	const cookie = "csrf_token_a=c; ory_kratos_session=s"
	t.Run("Cookie만 있는 메일 복구 세션의 비밀번호 변경은 Cookie 그대로 whoami를 물은 뒤 넘긴다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{cookie: recoverySession}}
		assertPassed(t, submitWith(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, passwordChange, "cookie", cookie))
		calls := kratos.calls()
		if len(calls) != 1 || calls[0].Header.Get("Cookie") != cookie || calls[0].Header.Values("X-Session-Token") != nil {
			t.Fatalf("whoami 요청: %+v", calls)
		}
	})
	t.Run("Cookie만 있는 비밀번호 로그인 세션의 비밀번호 변경은 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{cookie: passwordSession}}
		assertForbidden(t, submitWith(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, passwordChange, "cookie", cookie))
	})
	t.Run("X-Session-Token과 Cookie가 함께 오면 둘 다 whoami에 보내고 X-Session-Token의 세션으로 판단한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": recoverySession, cookie: passwordSession}}
		assertPassed(t, submitWith(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, passwordChange,
			"x-session-token", "st", "cookie", cookie))
		calls := kratos.calls()
		if len(calls) != 1 || calls[0].Header.Get("Cookie") != cookie || calls[0].Header.Get("X-Session-Token") != "st" {
			t.Fatalf("whoami 요청: %+v", calls)
		}
	})
	t.Run("Cookie가 빈 값이고 X-Session-Token도 없으면 whoami를 묻지 않고 403으로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"": recoverySession}}
		assertForbidden(t, submitWith(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, passwordChange, "cookie", ""))
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
}

func TestProcessSettingsWhoami(t *testing.T) {
	unexpected := []struct {
		name   string
		status int
		body   string
	}{
		{"끝난 세션(401)", 0, ""},
		{"200이지만 JSON이 아닌 본문", 200, "not json"},
		{"200이지만 JSON 배열", 200, `[{"method":"code_recovery"}]`},
		{"authentication_methods가 빈 세션", 200, `{"authentication_methods":[]}`},
		{"authentication_methods가 객체인 세션", 200, `{"authentication_methods":{"method":"code_recovery"}}`},
		{"마지막 인증 방법이 객체가 아닌 세션", 200, `{"authentication_methods":["code_recovery"]}`},
		{"500 응답", 500, recoverySession},
		{"302 리다이렉트", http.StatusFound, ""},
	}
	for _, u := range unexpected {
		t.Run("whoami가 "+u.name+"으로 답하면 403으로 답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": u.body}, status: u.status}
			assertForbidden(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, "st", passwordChange))
			if n := len(kratos.calls()); n != 1 {
				t.Fatalf("whoami %d번", n)
			}
		})
	}
	t.Run("Kratos에 닿지 않으면 502로 답한다", func(t *testing.T) {
		httpServer := httptest.NewServer(http.NotFoundHandler())
		httpServer.Close()
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Sessions: whoami.New(httpServer.URL)}})()
		resp := settingsSubmit(t, stream, "POST", settingsPath, jsonType, "st", passwordChange)
		if resp.GetImmediateResponse().GetStatus().GetCode() != 502 || string(resp.GetImmediateResponse().GetBody()) != `{"detail":"Authentication service unavailable"}` {
			t.Fatalf("응답: %v", resp)
		}
	})
}

func TestProcessSettingsRequests(t *testing.T) {
	for _, path := range []string{"/identity/self-service/settings/?flow=a", "/identity/self-service/Settings?flow=a", "/identity/Self-Service/SETTINGS"} {
		t.Run("표기가 다른 "+path+"도 설정 제출로 보고 비밀번호 로그인 세션이면 403으로 답한다", func(t *testing.T) {
			kratos := &fakeWhoami{sessions: map[string]string{"st": passwordSession}}
			assertForbidden(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", path, jsonType, "st", passwordChange))
		})
	}
	t.Run("설정 플로우를 만드는 GET과 설정 GET 제출은 whoami를 묻지 않고 넘긴다", func(t *testing.T) {
		kratos := &fakeWhoami{}
		stream := newSettingsServer(t, kratos, nil)
		for _, path := range []string{"/identity/self-service/settings/api", "/identity/self-service/settings?flow=a"} {
			if resp := exchange(t, stream(), requestHeaders("GET", path, "", true)); resp.GetRequestHeaders() == nil {
				t.Fatalf("%s 거절함: %v", path, resp)
			}
		}
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
	t.Run("넘긴 설정 제출에 Kratos가 200으로 답하면 courier를 부른다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": recoverySession}}
		httpServer := httptest.NewServer(kratos)
		t.Cleanup(httpServer.Close)
		courier := &fakeCourier{}
		stream := streams(t, &extproc.Server{Courier: courier, Rules: policy.Rules{Sessions: whoami.New(httpServer.URL)}})()
		assertPassed(t, settingsSubmit(t, stream, "POST", settingsPath, jsonType, "st", passwordChange))
		exchange(t, stream, responseHeaders("200"))
		if courier.count() != 1 {
			t.Fatalf("courier 호출 %d번", courier.count())
		}
	})
}

func TestProcessSettingsRuleOrder(t *testing.T) {
	t.Run("읽을 수 없는 본문의 설정 제출은 whoami를 묻지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		for _, body := range []string{`{not json`, `{"method":"password","method":"profile"}`, `{"method":"password","Method":"profile"}`} {
			kratos := &fakeWhoami{sessions: map[string]string{"st": recoverySession}}
			assertUnreadableBody(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath, jsonType, "st", body))
			if n := len(kratos.calls()); n != 0 {
				t.Fatalf("%s: whoami %d번", body, n)
			}
		}
	})
	t.Run("쿼리 문자열에 flow 밖의 키가 있는 설정 제출은 whoami를 묻지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		kratos := &fakeWhoami{sessions: map[string]string{"st": recoverySession}}
		assertUnreadableBody(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", settingsPath+"&method=password", jsonType, "st", passwordChange))
		if n := len(kratos.calls()); n != 0 {
			t.Fatalf("whoami %d번", n)
		}
	})
	t.Run("IP 한도에 닿은 IP의 설정 제출도 IP로 세지 않아 넘긴다", func(t *testing.T) {
		l, _ := newTestLimiter()
		stream := newSettingsServer(t, &fakeWhoami{sessions: map[string]string{"st": recoverySession}}, l)
		for range 60 {
			exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1", true))
		}
		assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange))
	})
}

// newSettingsLimitStreams는 sessions로 답하는 whoami와 제출을 세는 Server를 띄우고, 그 Counter의 시계를 돌려준다.
func newSettingsLimitStreams(t *testing.T, sessions map[string]string) (func() extprocv3.ExternalProcessor_ProcessClient, *clock) {
	t.Helper()
	l, c := newTestLimiter()
	return newSettingsServer(t, &fakeWhoami{sessions: sessions}, l), c
}

func TestProcessSettingsLimit(t *testing.T) {
	t.Run("같은 identity의 설정 제출은 10번까지 넘기고 11번째는 한도 10의 429로 답하며 다른 identity는 넘긴다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"a": recoverySession, "b": `{"identity":{"id":"identity-2"},"authentication_methods":[{"method":"code_recovery"}]}`})
		for i := range 10 {
			if resp := settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "a", passwordChange); resp.GetRequestBody() == nil {
				t.Fatalf("%d번째를 거절함: %v", i+1, resp)
			}
		}
		resp := settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "a", passwordChange)
		if resp.GetImmediateResponse().GetStatus().GetCode() != 429 || rateLimitLimit(resp) != "10" {
			t.Fatalf("11번째: %v", resp)
		}
		assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "b", passwordChange))
	})
	t.Run("토큰이 달라도 같은 identity면 함께 센다", func(t *testing.T) {
		sessions := map[string]string{}
		for i := range 11 {
			sessions["t"+strconv.Itoa(i)] = recoverySession
		}
		stream, _ := newSettingsLimitStreams(t, sessions)
		for i := range 10 {
			assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "t"+strconv.Itoa(i), passwordChange))
		}
		if resp := settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "t10", passwordChange); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("11번째: %v", resp)
		}
	})
	t.Run("identity id가 없는 세션의 설정 제출은 클라이언트 IP로 10번까지 센다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"st": `{"authentication_methods":[{"method":"code_recovery"}]}`})
		for range 10 {
			assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange))
		}
		if resp := settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange); resp.GetImmediateResponse().GetStatus().GetCode() != 429 {
			t.Fatalf("11번째: %v", resp)
		}
	})
}

func TestProcessSettingsLimitNotCounted(t *testing.T) {
	t.Run("한도에 닿은 identity도 60초가 지나면, 그리고 다른 메서드면 넘긴다", func(t *testing.T) {
		stream, c := newSettingsLimitStreams(t, map[string]string{"st": recoverySession})
		for range 10 {
			settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange)
		}
		assertPassed(t, settingsSubmit(t, stream(), "PUT", settingsPath, jsonType, "st", passwordChange))
		c.t = c.t.Add(policy.DefaultLimits.Window)
		assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange))
	})
	t.Run("세션 규칙으로 거절한 설정 제출은 세지 않아 70번 거절한 뒤에도 넘긴다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"st": recoverySession, "pw": passwordSession})
		for range 70 {
			assertForbidden(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "pw", passwordChange))
		}
		assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange))
	})
	t.Run("본문의 표현으로 거절한 설정 제출은 세지 않는다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"st": recoverySession})
		for range 70 {
			assertUnreadableBody(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", `{"method":"password","traits.name":"x"}`))
		}
		assertPassed(t, settingsSubmit(t, stream(), "POST", settingsPath, jsonType, "st", passwordChange))
	})
}
