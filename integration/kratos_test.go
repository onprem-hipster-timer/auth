//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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
	resp := send(t, "GET", "/identity/self-service/settings/api", http.Header{"Accept": {"application/json"}, "X-Session-Token": {token}}, "")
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
	req, err := http.NewRequestWithContext(t.Context(), "GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("%s: %v", url, err)
	}
}

// 수신 서버가 받은 메일의 제목에 들어 있는 말. 이메일 인증 코드 메일과 계정 복구 코드 메일을 구분한다.
const (
	verificationMail = "to verify your account"
	recoveryMail     = "to recover access to your account"
)

// mailIDs는 수신 서버가 받은 email의 메일 중 제목에 subject가 들어 있는 메일의 id다.
func mailIDs(t *testing.T, email, subject string) []string {
	t.Helper()
	var list struct {
		Messages []struct {
			ID      string
			Subject string
			To      []struct{ Address string }
		}
	}
	getJSON(t, mailSink+"/api/v1/messages", &list)
	var ids []string
	for _, m := range list.Messages {
		if len(m.To) == 1 && m.To[0].Address == email && strings.Contains(m.Subject, subject) {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// mailCode는 Kratos courier가 SMTP로 보내 수신 서버가 받은 email의 메일 중 제목에 subject가, 본문에 text가 들어 있고 id가
// before에 없는 메일에서 6자리 코드를 읽는다. 그런 메일이 올 때까지 20초 기다리고, 둘 이상이면 실패한다.
func mailCode(t *testing.T, email, subject, text string, before []string) string {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		var codes []string
		for _, id := range mailIDs(t, email, subject) {
			if slices.Contains(before, id) {
				continue
			}
			var message struct{ Text string }
			getJSON(t, mailSink+"/api/v1/message/"+id, &message)
			if strings.Contains(message.Text, text) {
				codes = append(codes, regexp.MustCompile(`\b[0-9]{6}\b`).FindString(message.Text))
			}
		}
		switch {
		case len(codes) > 1:
			t.Fatalf("%s로 보낸 %q 메일 중 본문에 %q가 들어 있는 새 메일 %d개", email, subject, text, len(codes))
		case len(codes) == 1 && codes[0] == "":
			t.Fatalf("%s로 보낸 %q 메일에 6자리 코드가 없음", email, subject)
		case len(codes) == 1:
			return codes[0]
		}
	}
	t.Fatalf("%s로 보낸 %q 메일 중 본문에 %q가 들어 있는 새 메일이 수신 서버에 없음", email, subject, text)
	return ""
}

// mailCount는 수신 서버가 받은 메일 중 수신자가 address인 메일 수다.
func mailCount(t *testing.T, address string) int {
	t.Helper()
	var list struct {
		Messages []struct {
			To []struct{ Address string }
		}
	}
	getJSON(t, mailSink+"/api/v1/messages", &list)
	n := 0
	for _, m := range list.Messages {
		for _, to := range m.To {
			if strings.EqualFold(to.Address, address) {
				n++
			}
		}
	}
	return n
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
	req, err := http.NewRequestWithContext(t.Context(), "POST", kratosAdmin+"/admin/identities", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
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

// addressStatus는 Kratos 관리 API로 읽은 identity의 첫 인증 주소의 status다.
func addressStatus(t *testing.T, identityID string) string {
	t.Helper()
	var identity struct {
		VerifiableAddresses []struct {
			Status string `json:"status"`
		} `json:"verifiable_addresses"`
	}
	getJSON(t, kratosAdmin+"/admin/identities/"+identityID, &identity)
	if len(identity.VerifiableAddresses) == 0 {
		t.Fatal("인증 주소가 없음")
	}
	return identity.VerifiableAddresses[0].Status
}

// sessionCount는 Kratos 관리 API로 identity의 세션 수를 센다.
func sessionCount(t *testing.T, identityID string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", kratosAdmin+"/admin/identities/"+identityID+"/sessions", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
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

// startKratosPolicy는 게스트 규칙을 켠 policy 서비스를 띄우고 Envoy가 policy 서비스를 거쳐 Kratos로 답할 때까지
// 기다린다. 접근 기록과 기록용 siteverify를 돌려준다. 테스트가 끝나면 policy 서비스를 멈춘다.
func startKratosPolicy(t *testing.T) (*lines, *siteverify) {
	t.Helper()
	access := &lines{}
	turnstile, verifyURL := newSiteverify(t)
	policyServer := policy.NewGRPCServer(&policy.Server{
		Courier:        &policy.MailSubmitHook{},
		Limiter:        policy.NewSubmitLimiter(policy.NewMemoryLimitStore(), policy.DefaultLimits),
		Sessions:       policy.NewSessionLookup("http://127.0.0.1:" + strconv.Itoa(layout.KratosPort)),
		AccessLog:      access,
		Guest:          &policy.Guest{SchemaID: "guest", Turnstile: policy.NewTurnstile(verifyURL, "integration-secret")},
		ClientIPHeader: "x-client-ip",
	})
	policyListener := listen(t, layout.PolicyPort)
	go func() { _ = policyServer.Serve(policyListener) }()
	t.Cleanup(policyServer.Stop)
	waitForEnvoy(t, "/identity/health/ready")
	return access, turnstile
}

// memberEmail은 실행마다 다른 회원 이메일이다.
func memberEmail() string {
	return "member-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"
}

// newMember는 Envoy로 API 플로우 비밀번호 가입을 제출하고 메일로 받은 코드로 이메일 인증을 마쳐 pw로 로그인하는 회원을 만들고
// 그 이메일을 반환한다.
func newMember(t *testing.T, pw string) string {
	t.Helper()
	email := memberEmail()
	verifyEmail(t, email, register(t, email, pw))
	return email
}

// verificationRequired는 resp가 세션 토큰 없는 403 session_verified_address_required 응답인지 검사하고 응답의
// continue_with에 있는 새 이메일 인증 플로우 id를 반환한다.
func verificationRequired(t *testing.T, resp reply) string {
	t.Helper()
	var refusal struct {
		Error struct {
			ID      string `json:"id"`
			Details struct {
				ContinueWith []struct {
					Flow struct {
						ID string `json:"id"`
					} `json:"flow"`
				} `json:"continue_with"`
			} `json:"details"`
		} `json:"error"`
	}
	if resp.status != 403 || sessionToken(resp.body) != "" || json.Unmarshal([]byte(resp.body), &refusal) != nil ||
		refusal.Error.ID != "session_verified_address_required" || len(refusal.Error.Details.ContinueWith) != 1 {
		t.Fatalf("로그인 응답: %d %s", resp.status, resp.body)
	}
	return refusal.Error.Details.ContinueWith[0].Flow.ID
}

// register는 Envoy로 API 플로우 비밀번호 가입을 제출하고 응답의 continue_with에 있는 이메일 인증 플로우 id를 반환한다.
// 응답에 세션 토큰이 있으면 실패한다.
func register(t *testing.T, email, pw string) string {
	t.Helper()
	resp := submit(t, "/identity/self-service/registration?flow="+newFlow(t, "registration"), nil,
		`{"method":"password","traits":{"email":"`+email+`"},"password":"`+pw+`"}`)
	var result struct {
		ContinueWith []struct {
			Action string `json:"action"`
			Flow   struct {
				ID string `json:"id"`
			} `json:"flow"`
		} `json:"continue_with"`
	}
	if resp.status != 200 || sessionToken(resp.body) != "" || json.Unmarshal([]byte(resp.body), &result) != nil ||
		len(result.ContinueWith) != 1 || result.ContinueWith[0].Action != "show_verification_ui" || result.ContinueWith[0].Flow.ID == "" {
		t.Fatalf("가입 응답: %d %s", resp.status, resp.body)
	}
	return result.ContinueWith[0].Flow.ID
}

// verifyEmail은 email로 온 인증 플로우 flow의 이메일 인증 코드(메일의 링크에 flow=<id>가 들어 있다)를 Envoy로 그 플로우에
// 제출하고 인증이 완료되었는지 검사한다.
func verifyEmail(t *testing.T, email, flow string) {
	t.Helper()
	code := mailCode(t, email, verificationMail, "flow="+flow, nil)
	resp := submit(t, "/identity/self-service/verification?flow="+flow, nil, `{"method":"code","code":"`+code+`"}`)
	if resp.status != 200 || !strings.Contains(resp.body, `"state":"passed_challenge"`) {
		t.Fatalf("인증 코드 제출 응답: %d %s", resp.status, resp.body)
	}
}

// loginToken은 Envoy로 email과 password의 API 플로우 비밀번호 로그인을 제출해 받은 세션 토큰을 반환한다.
func loginToken(t *testing.T, email string) string {
	t.Helper()
	resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
		`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
	token := sessionToken(resp.body)
	if resp.status != 200 || token == "" {
		t.Fatalf("로그인 응답: %d %s", resp.status, resp.body)
	}
	return token
}

// recoverySession은 email로 복구 코드를 요청하고, Kratos courier가 SMTP로 보낸 코드를 제출해 받은 세션 토큰과 설정 플로우
// id를 돌려준다.
func recoverySession(t *testing.T, email string) (recoveryToken, settingsFlow string) {
	t.Helper()
	flow := newFlow(t, "recovery")
	// 복구 메일에는 플로우 id가 없으므로 요청 전에 받은 복구 메일을 제외하고 새 메일 하나를 읽는다
	before := mailIDs(t, email, recoveryMail)
	sent := submit(t, "/identity/self-service/recovery?flow="+flow, nil, `{"method":"code","email":"`+email+`"}`)
	if sent.status != 200 {
		t.Fatalf("복구 코드 요청 응답: %d %s", sent.status, sent.body)
	}
	code := mailCode(t, email, recoveryMail, "", before)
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
	return recoveryToken, settingsFlow
}

func TestEnvoyWithKratosPasswordLogin(t *testing.T) {
	access, _ := startKratosPolicy(t)
	email := memberEmail()

	t.Run("API 플로우로 비밀번호 가입을 제출하면 세션 토큰 없이 이메일 인증 플로우를 받는다", func(t *testing.T) {
		register(t, email, password)
	})

	var verification string
	t.Run("이메일 인증 전의 비밀번호 로그인은 세션 토큰 없이 403 session_verified_address_required와 새 이메일 인증 플로우로 응답한다", func(t *testing.T) {
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
		verification = verificationRequired(t, resp)
	})

	t.Run("로그인 응답의 이메일 인증 플로우에 메일로 받은 코드를 Envoy로 제출하면 이메일 인증이 완료된다", func(t *testing.T) {
		verifyEmail(t, email, verification)
	})

	t.Run("Cookie가 붙은 API 플로우 로그인 제출을 Kratos에 바로 보내면 Kratos가 400으로 답한다", func(t *testing.T) {
		flow := newFlow(t, "login")
		req, err := http.NewRequestWithContext(t.Context(), "POST", "http://127.0.0.1:"+strconv.Itoa(layout.KratosPort)+"/self-service/login?flow="+flow,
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
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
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
}

func TestEnvoyWithKratosPasswordChange(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)
	token := loginToken(t, email)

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
		recoveryToken, settingsFlow := recoverySession(t, email)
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
		resp := send(t, "GET", "/identity/self-service/login/api", http.Header{"Accept": {"application/json"}}, "")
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
}

func TestEnvoyWithKratosRefusals(t *testing.T) {
	startKratosPolicy(t)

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
}

const unreadableBodyJSON = `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`

// newFlow는 API 플로우(kind: login, registration)를 만들고 그 id를 돌려준다.
func newFlow(t *testing.T, kind string) string {
	t.Helper()
	resp := send(t, "GET", "/identity/self-service/"+kind+"/api", http.Header{"Accept": {"application/json"}}, "")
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
	resp := send(t, "POST", path, header, body)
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

func TestEnvoyWithKratosClientAddress(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	t.Run("클라이언트 주소 헤더를 붙여 로그인하면 세션 기기 정보에 Envoy가 연결한 주소가 기록되고 위치는 비어 있다", func(t *testing.T) {
		header := http.Header{"User-Agent": {"client-address-test"}}
		for i, name := range policy.ClientAddressHeaders {
			header.Set(name, "198.51.100."+strconv.Itoa(i+1))
		}
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), header,
			`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {sessionToken(resp.body)}}, "")
		var session struct {
			Devices []struct {
				IPAddress string `json:"ip_address"`
				Location  string `json:"location"`
				UserAgent string `json:"user_agent"`
			} `json:"devices"`
		}
		if resp.status != 200 || json.Unmarshal([]byte(whoami.body), &session) != nil || len(session.Devices) != 1 {
			t.Fatalf("로그인 응답 %d, whoami: %s", resp.status, whoami.body)
		}
		d := session.Devices[0]
		if !strings.HasPrefix(d.IPAddress, "127.0.0.1:") || d.Location != "" || d.UserAgent != "client-address-test" {
			t.Fatalf("기기 정보: %+v", d)
		}
	})
}
