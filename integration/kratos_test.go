//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/grpc"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const password = "Kx9!vQ2#mPz7Lw4$"

func TestEnvoyWithKratos(t *testing.T) {
	policyServer := grpc.NewServer()
	extprocv3.RegisterExternalProcessorServer(policyServer, &policy.Server{Courier: policy.NewJobCourier(""), Limiter: policy.NewSubmitLimiter()})
	go policyServer.Serve(listen(t, layout.PolicyPort))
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
		resp.Body.Close()
		if resp.StatusCode != 400 {
			t.Fatalf("Kratos 응답 %d", resp.StatusCode)
		}
	})

	var token string
	t.Run("Cookie가 붙은 API 플로우 비밀번호 로그인을 Envoy로 제출하면 세션 토큰을 받고, 그 토큰으로 whoami가 200이다", func(t *testing.T) {
		flow := newFlow(t, "login")
		resp := submit(t, "/identity/self-service/login?flow="+flow, http.Header{"Cookie": {"a=1"}},
			`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
		token = sessionToken(resp.body)
		if resp.status != 200 || token == "" {
			t.Fatalf("로그인 응답: %d %s", resp.status, resp.body)
		}
		whoami := send("GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
		if whoami.err != nil || whoami.status != 200 || !strings.Contains(whoami.body, email) {
			t.Fatalf("whoami 응답: %+v", whoami)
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
			`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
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
	for _, s := range spellings {
		want := map[bool]string{true: "policy 서비스가 400으로 거절한다", false: "로그인 제출로 처리되지 않는다"}[s.checked]
		t.Run(s.path+"로 맞는 비밀번호와 flow 밖의 쿼리 키를 보내면 "+want, func(t *testing.T) {
			flow := newFlow(t, "login")
			resp := submit(t, s.path+"?flow="+flow+"&x=1", nil,
				`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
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

// newFlow는 API 플로우(kind: login, registration)를 만들고 그 id를 돌려준다
func newFlow(t *testing.T, kind string) string {
	t.Helper()
	resp := send("GET", "/identity/self-service/"+kind+"/api", http.Header{"Accept": {"application/json"}}, "")
	var flow struct{ ID string }
	if resp.err != nil || resp.status != 200 || json.Unmarshal([]byte(resp.body), &flow) != nil || flow.ID == "" {
		t.Fatalf("%s 플로우를 만들지 못함: %+v", kind, resp)
	}
	return flow.ID
}

// submit은 JSON 본문을 header와 함께 POST한다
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
	json.Unmarshal([]byte(body), &data)
	return data.SessionToken
}
