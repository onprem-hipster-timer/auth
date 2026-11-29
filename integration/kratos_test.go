//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/grpc"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const (
	password    = "Kx9!vQ2#mPz7Lw4$"
	newPassword = "Rt5@wN8!cLq3Zy6&"
)

// newSettingsFlow는 token의 세션으로 API 설정 플로우를 만들고 그 id를 돌려준다.
func newSettingsFlow(t *testing.T, token string) string {
	t.Helper()
	resp := send("GET", "/identity/self-service/settings/api", http.Header{"Accept": {"application/json"}, "X-Session-Token": {token}}, "")
	var flow struct{ ID string }
	if resp.err != nil || resp.status != 200 || json.Unmarshal([]byte(resp.body), &flow) != nil || flow.ID == "" {
		t.Fatalf("설정 플로우를 만들지 못함: %+v", resp)
	}
	return flow.ID
}

// mailSink는 통합 테스트의 SMTP 수신 서버(mailpit)의 HTTP API다.
const mailSink = "http://127.0.0.1:8025"

// getJSON은 url의 JSON 응답을 out에 읽는다.
func getJSON(t *testing.T, url string, out any) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("%s: %v", url, err)
	}
}

// recoveryCode는 Kratos courier가 SMTP로 보내 수신 서버가 받은 email의 메일에서 복구 코드를 읽는다. 메일이 올 때까지 20초 기다린다.
func recoveryCode(t *testing.T, email string) string {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		var list struct {
			Messages []struct {
				ID string
				To []struct{ Address string }
			}
		}
		getJSON(t, mailSink+"/api/v1/messages", &list)
		for _, m := range list.Messages {
			if len(m.To) != 1 || m.To[0].Address != email {
				continue
			}
			var message struct{ Text string }
			getJSON(t, mailSink+"/api/v1/message/"+m.ID, &message)
			if code := regexp.MustCompile(`\b[0-9]{6}\b`).FindString(message.Text); code != "" {
				return code
			}
		}
	}
	t.Fatalf("%s로 보낸 복구 코드 메일이 수신 서버에 없음", email)
	return ""
}

const kratosAdmin = "http://127.0.0.1:4434"

// newGuestIdentity는 Kratos 관리 API로 handle을 인증한 주소로 둔 guest schema identity를 만들고 그 id를 돌려준다.
func newGuestIdentity(t *testing.T, handle, name string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"schema_id":            "guest",
		"traits":               map[string]any{"handle": handle, "name": name},
		"state":                "active",
		"credentials":          map[string]any{"password": map[string]any{"config": map[string]any{"password": password}}},
		"verifiable_addresses": []any{map[string]any{"value": handle, "via": "email", "verified": true, "status": "completed"}},
	})
	resp, err := client.Post(kratosAdmin+"/admin/identities", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var identity struct{ ID string }
	if err := json.NewDecoder(resp.Body).Decode(&identity); err != nil || resp.StatusCode != 201 || identity.ID == "" {
		t.Fatalf("게스트 identity를 만들지 못함: %d %v", resp.StatusCode, err)
	}
	return identity.ID
}

// sessionCount는 Kratos 관리 API로 identity의 세션 수를 센다.
func sessionCount(t *testing.T, identityID string) int {
	t.Helper()
	resp, err := client.Get(kratosAdmin + "/admin/identities/" + identityID + "/sessions")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var sessions []any
	if err := json.NewDecoder(resp.Body).Decode(&sessions); err != nil {
		t.Fatalf("세션 목록: %d %v", resp.StatusCode, err)
	}
	return len(sessions)
}

func TestEnvoyWithKratos(t *testing.T) {
	policyServer := grpc.NewServer()
	access := &lines{}
	turnstile, verifyURL := newSiteverify(t)
	extprocv3.RegisterExternalProcessorServer(policyServer, &policy.Server{
		Courier:        &policy.MailSubmitHook{},
		Limiter:        policy.NewSubmitLimiter(),
		Sessions:       policy.NewSessionLookup("http://127.0.0.1:" + strconv.Itoa(layout.KratosPort)),
		AccessLog:      access,
		Guest:          &policy.Guest{SchemaID: "guest", Turnstile: policy.NewTurnstile(verifyURL, "integration-secret")},
		ClientIPHeader: "x-client-ip",
	})
	policyListener := listen(t, layout.PolicyPort)
	go func() { _ = policyServer.Serve(policyListener) }()
	t.Cleanup(policyServer.Stop)
	waitForEnvoy(t, "/identity/health/ready")

	email := "member-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"

	t.Run("API 플로우로 비밀번호 가입을 제출하면 Envoy를 거쳐 세션 토큰을 받는다", func(t *testing.T) {
		flow := newFlow(t, "registration")
		resp := submit(t, "/identity/self-service/registration?flow="+flow, nil,
			`{"method":"password","traits":{"email":"`+email+`"},"password":"`+password+`"}`)
		if resp.status != 200 || sessionToken(resp.body) == "" {
			t.Fatalf("가입 응답: %d %s", resp.status, resp.body)
		}
	})

	t.Run("Cookie가 붙은 API 플로우 로그인 제출을 Kratos에 바로 보내면 Kratos가 400으로 답한다", func(t *testing.T) {
		flow := newFlow(t, "login")
		req, err := http.NewRequest("POST", "http://127.0.0.1:"+strconv.Itoa(layout.KratosPort)+"/self-service/login?flow="+flow,
			strings.NewReader(`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header = http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json"}, "Cookie": {"a=1"}}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != 400 {
			t.Fatalf("Kratos 응답 %d", resp.StatusCode)
		}
	})

	var token string
	t.Run("Cookie가 붙은 API 플로우 비밀번호 로그인을 Envoy로 제출하면 세션 토큰을 받고, whoami의 identity id로 접근 기록 한 줄이 남는다", func(t *testing.T) {
		access.take()
		flow := newFlow(t, "login")
		resp := submit(t, "/identity/self-service/login?flow="+flow, http.Header{"Cookie": {"a=1"}, "X-Client-Ip": {"203.0.113.5"}},
			`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
		token = sessionToken(resp.body)
		if resp.status != 200 || token == "" {
			t.Fatalf("로그인 응답: %d %s", resp.status, resp.body)
		}
		whoami := send("GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
		var session struct {
			Identity struct{ ID string }
		}
		if whoami.err != nil || whoami.status != 200 || !strings.Contains(whoami.body, email) ||
			json.Unmarshal([]byte(whoami.body), &session) != nil || session.Identity.ID == "" {
			t.Fatalf("whoami 응답: %+v", whoami)
		}
		got := access.take()
		t.Logf("접근 기록: %q", got)
		if len(got) != 1 || !strings.Contains(got[0], `"event":"login","identity_id":"`+session.Identity.ID+`","ip":"203.0.113.5"`) {
			t.Fatalf("접근 기록: %q", got)
		}
	})

	t.Run("비밀번호 로그인 세션의 비밀번호 변경 제출은 Kratos에 닿지 않고 403 settings_require_email_recovery로 답한다", func(t *testing.T) {
		flow := newSettingsFlow(t, token)
		resp := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {token}},
			`{"method":"password","password":"`+newPassword+`"}`)
		want := `{"error":{"id":"settings_require_email_recovery","code":403,"status":"Forbidden","reason":"비밀번호는 메일로 받은 코드로 본인 확인을 마친 뒤에만 바꿀 수 있습니다."}}`
		if resp.status != 403 || resp.body != want {
			t.Fatalf("설정 응답: %d %s", resp.status, resp.body)
		}
	})

	t.Run("Kratos courier가 SMTP로 보낸 복구 코드로 만든 세션은 비밀번호를 바꾸고, 바꾼 비밀번호로 로그인한다", func(t *testing.T) {
		flow := newFlow(t, "recovery")
		sent := submit(t, "/identity/self-service/recovery?flow="+flow, nil, `{"method":"code","email":"`+email+`"}`)
		if sent.status != 200 {
			t.Fatalf("복구 코드 요청 응답: %d %s", sent.status, sent.body)
		}
		code := recoveryCode(t, email)
		recovered := submit(t, "/identity/self-service/recovery?flow="+flow, nil, `{"method":"code","code":"`+code+`"}`)
		var result struct {
			ContinueWith []struct {
				Action          string `json:"action"`
				OrySessionToken string `json:"ory_session_token"`
				Flow            struct {
					ID string `json:"id"`
				} `json:"flow"`
			} `json:"continue_with"`
		}
		if err := json.Unmarshal([]byte(recovered.body), &result); err != nil {
			t.Fatal(err)
		}
		var recoveryToken, settingsFlow string
		for _, c := range result.ContinueWith {
			switch c.Action {
			case "set_ory_session_token":
				recoveryToken = c.OrySessionToken
			case "show_settings_ui":
				settingsFlow = c.Flow.ID
			}
		}
		t.Logf("복구 코드 제출 응답 %d, 설정 플로우 %q", recovered.status, settingsFlow)
		if recoveryToken == "" || settingsFlow == "" {
			t.Fatalf("복구 코드 제출 응답: %d %s", recovered.status, recovered.body)
		}
		changed := submit(t, "/identity/self-service/settings?flow="+settingsFlow,
			http.Header{"X-Session-Token": {recoveryToken}, "Authorization": {"Bearer " + token}},
			`{"method":"password","password":"`+newPassword+`"}`)
		if changed.status != 200 || !strings.Contains(changed.body, `"state":"success"`) {
			t.Fatalf("설정 응답: %d %s", changed.status, changed.body)
		}
		login := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
		if login.status != 200 || sessionToken(login.body) == "" {
			t.Fatalf("바꾼 비밀번호 로그인 응답: %d %s", login.status, login.body)
		}
	})

	t.Run("로그인 플로우의 ui.action은 접두사가 붙은 Envoy 주소이고, 그 주소로 제출하면 세션 토큰을 받는다", func(t *testing.T) {
		resp := send("GET", "/identity/self-service/login/api", http.Header{"Accept": {"application/json"}}, "")
		var flow struct {
			ID string
			UI struct{ Action string }
		}
		if resp.err != nil || json.Unmarshal([]byte(resp.body), &flow) != nil {
			t.Fatalf("플로우: %+v", resp)
		}
		want := envoyURL + "/identity/self-service/login?flow=" + flow.ID
		if flow.UI.Action != want {
			t.Fatalf("ui.action %q", flow.UI.Action)
		}
		login := submit(t, strings.TrimPrefix(flow.UI.Action, envoyURL), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
		if login.status != 200 || sessionToken(login.body) == "" {
			t.Fatalf("로그인 응답: %d %s", login.status, login.body)
		}
	})

	t.Run("ASCII 밖의 문자가 든 식별자로 로그인을 제출하면 Kratos에 닿지 않고 400 invalid_identifier로 답한다", func(t *testing.T) {
		flow := newFlow(t, "login")
		resp := submit(t, "/identity/self-service/login?flow="+flow, nil,
			`{"method":"password","identifier":"mémber@example.com","password":"`+password+`"}`)
		want := `{"error":{"id":"invalid_identifier","code":400,"status":"Bad Request","reason":"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}}`
		if resp.status != 400 || resp.body != want {
			t.Fatalf("응답: %d %s", resp.status, resp.body)
		}
	})

	t.Run("traits를 문자열로 보낸 가입 제출은 Kratos에 닿지 않고 400 invalid_request_body로 답한다", func(t *testing.T) {
		flow := newFlow(t, "registration")
		resp := submit(t, "/identity/self-service/registration?flow="+flow, nil,
			`{"method":"password","traits":"{\"email\":\"other@example.com\"}","password":"`+password+`"}`)
		if resp.status != 400 || resp.body != unreadableBodyJSON {
			t.Fatalf("응답: %d %s", resp.status, resp.body)
		}
	})

	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	guestID := newGuestIdentity(t, handle, "민수")
	guestLogin := `{"method":"password","identifier":"` + handle + `","password":"` + password + `"}`

	t.Run("통과하지 못하는 X-Turnstile-Token을 붙인 게스트 handle 로그인은 403 guest_verification_failed로 답하고 Kratos에 세션이 생기지 않는다", func(t *testing.T) {
		before := sessionCount(t, guestID)
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"reject-1"}}, guestLogin)
		tokens := turnstile.take()
		if resp.status != 403 || !strings.Contains(resp.body, `"guest_verification_failed"`) || len(tokens) != 1 || tokens[0] != "reject-1" ||
			sessionCount(t, guestID) != before {
			t.Fatalf("응답 %d %s, siteverify %q", resp.status, resp.body, tokens)
		}
	})

	var guestToken string
	t.Run("관리 API로 만든 게스트 identity는 통과하는 X-Turnstile-Token을 붙여 handle로 로그인하면 세션 토큰을 받고 세션이 하나 생긴다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-1"}}, guestLogin)
		guestToken = sessionToken(resp.body)
		tokens := turnstile.take()
		if resp.status != 200 || guestToken == "" || len(tokens) != 1 || tokens[0] != "accept-1" || sessionCount(t, guestID) != 1 {
			t.Fatalf("응답 %d %s, siteverify %q, 세션 %d개", resp.status, resp.body, tokens, sessionCount(t, guestID))
		}
	})

	t.Run("게스트 세션의 이름 변경은 통과하는 X-Turnstile-Token을 붙이면 Kratos가 받아 whoami의 이름이 바뀐다", func(t *testing.T) {
		flow := newSettingsFlow(t, guestToken)
		body := `{"method":"profile","traits":{"handle":"` + handle + `","name":"철수"}}`
		refused := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {guestToken}}, body)
		if refused.status != 403 || !strings.Contains(refused.body, `"guest_verification_failed"`) {
			t.Fatalf("토큰 없는 설정 응답: %d %s", refused.status, refused.body)
		}
		changed := submit(t, "/identity/self-service/settings?flow="+flow, http.Header{"X-Session-Token": {guestToken}, "X-Turnstile-Token": {"accept-2"}}, body)
		whoami := send("GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {guestToken}}, "")
		if changed.status != 200 || !strings.Contains(changed.body, `"state":"success"`) || !strings.Contains(whoami.body, `"name":"철수"`) {
			t.Fatalf("설정 응답: %d %s, whoami: %s", changed.status, changed.body, whoami.body)
		}
		turnstile.take()
	})

	t.Run("게스트 규칙을 켜도 회원은 X-Turnstile-Token 없이 로그인하고 siteverify를 부르지 않는다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
		if tokens := turnstile.take(); resp.status != 200 || sessionToken(resp.body) == "" || len(tokens) != 0 {
			t.Fatalf("응답 %d %s, siteverify %q", resp.status, resp.body, tokens)
		}
	})

	// 쿼리 문자열의 x=1은 로그인 제출 검사에 걸린다. 검사하는 표기는 policy 서비스가 400으로 답하고,
	// 검사하지 않고 넘기는 표기는 Kratos가 로그인 제출로 처리하지 않거나 Kratos에 닿지 않아야 한다(세션 토큰도 플로우도 돌려주지 않는다)
	spellings := []struct {
		path    string
		checked bool
	}{
		{"/identity/self-service/login", true},
		{"/identity/self-service/login/", true},
		{"/identity/Self-Service/Login", true},
		{"/identity/self-service/%6cogin", true},
		{"/identity/%2e%2e/identity/self-service/login", true},
		{"/identity//self-service/login", false},
		{"/identity/self-service//login", false},
		{"/identity/self-service/login%2F", false},
		{"/identity/self-service/login;a=b", false},
		{"/identity/self-service/login/..%2Flogin", false},
		{"//identity/self-service/login", false},
		{"/Identity/self-service/login", false},
	}
	for i, s := range spellings {
		want := map[bool]string{true: "policy 서비스가 400으로 거절한다", false: "로그인 제출로 처리되지 않는다"}[s.checked]
		t.Run(s.path+"로 맞는 비밀번호와 flow 밖의 쿼리 키를 보내면 "+want, func(t *testing.T) {
			flow := newFlow(t, "login")
			// 표기마다 IP를 달리해 같은 식별자의 요청 한도에 닿지 않게 한다
			resp := submit(t, s.path+"?flow="+flow+"&x=1", http.Header{"X-Client-Ip": {"198.51.100." + strconv.Itoa(i+1)}},
				`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
			t.Logf("%s → %d Location=%q %s", s.path, resp.status, resp.header.Get("Location"), resp.body)
			refused := resp.status == 400 && resp.body == unreadableBodyJSON
			processed := sessionToken(resp.body) != "" || strings.Contains(resp.body, flow)
			if refused != s.checked || processed {
				t.Fatalf("policy 거절 %v, Kratos 처리 %v: %d %s", refused, processed, resp.status, resp.body)
			}
		})
	}
}

const unreadableBodyJSON = `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`

// newFlow는 API 플로우(kind: login, registration)를 만들고 그 id를 돌려준다.
func newFlow(t *testing.T, kind string) string {
	t.Helper()
	resp := send("GET", "/identity/self-service/"+kind+"/api", http.Header{"Accept": {"application/json"}}, "")
	var flow struct{ ID string }
	if resp.err != nil || resp.status != 200 || json.Unmarshal([]byte(resp.body), &flow) != nil || flow.ID == "" {
		t.Fatalf("%s 플로우를 만들지 못함: %+v", kind, resp)
	}
	return flow.ID
}

// submit은 JSON 본문을 header와 함께 POST한다.
func submit(t *testing.T, path string, header http.Header, body string) reply {
	t.Helper()
	if header == nil {
		header = http.Header{}
	}
	header.Set("Content-Type", "application/json")
	header.Set("Accept", "application/json")
	resp := send("POST", path, header, body)
	if resp.err != nil {
		t.Fatal(resp.err)
	}
	return resp
}

func sessionToken(body string) string {
	var data struct {
		SessionToken string `json:"session_token"`
	}
	if json.Unmarshal([]byte(body), &data) != nil {
		return ""
	}
	return data.SessionToken
}
