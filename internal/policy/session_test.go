package policy

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

const (
	recoverySession          = `{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"code_recovery"}]}`
	passwordSession          = `{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"password"}]}`
	refreshedRecoverySession = `{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"code_recovery"},{"method":"password"}]}`
	passwordChange           = `{"method":"password","password":"New-Pass-123"}`
)

// whoami는 토큰마다 정한 상태와 본문으로 /sessions/whoami에 답하는 Kratos 자리의 서버다. X-Session-Token이 없으면 Cookie
// 헤더 값으로 세션을 찾는다.
type whoami struct {
	mu       sync.Mutex
	sessions map[string]string // 토큰이나 Cookie 헤더 값 → 200 본문
	status   int               // 0이 아니면 이 상태로 답한다
	delay    time.Duration
	requests []*http.Request
}

func (k *whoami) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.mu.Lock()
	k.requests = append(k.requests, r)
	key := r.Header.Get("X-Session-Token")
	if key == "" {
		key = r.Header.Get("Cookie")
	}
	session, ok := k.sessions[key]
	status, delay := k.status, k.delay
	k.mu.Unlock()
	time.Sleep(delay)
	if status == http.StatusFound {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
		return
	}
	if status != 0 {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(session))
		return
	}
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"id":"session_inactive"}}`))
		return
	}
	_, _ = w.Write([]byte(session))
}

func (k *whoami) calls() []*http.Request {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.requests)
}

// newSettingsServer는 whoami를 Kratos로 쓰는 Server를 띄워 스트림을 여는 함수를 돌려준다.
func newSettingsServer(t *testing.T, kratos *whoami, limiter *SubmitLimiter) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	httpServer := httptest.NewServer(kratos)
	t.Cleanup(httpServer.Close)
	return streams(t, &Server{Courier: &fakeCourier{}, Limiter: limiter, Sessions: NewSessionLookup(httpServer.URL)})
}

// settingsSubmit은 token과 함께 settingsPath로 JSON 본문 설정 제출 하나를 보내고 그 답을 돌려준다.
func settingsSubmit(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, token, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	req := &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(
			":method", method, ":path", settingsPath, "content-type", jsonType, "x-session-token", token,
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
	assertResponse(t, resp, settingsForbidden)
}

func assertPassed(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	if resp.GetRequestBody() == nil || resp.GetRequestBody().GetResponse().GetBodyMutation() != nil {
		t.Fatalf("넘기지 않음: %v", resp)
	}
}

const settingsPath = "/identity/self-service/settings?flow=a"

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
			kratos := &whoami{sessions: map[string]string{"st": u.body}, status: u.status}
			assertForbidden(t, settingsSubmit(t, newSettingsServer(t, kratos, nil)(), "POST", "st", passwordChange))
			if n := len(kratos.calls()); n != 1 {
				t.Fatalf("whoami %d번", n)
			}
		})
	}
	t.Run("Kratos에 닿지 않으면 502로 답한다", func(t *testing.T) {
		httpServer := httptest.NewServer(http.NotFoundHandler())
		httpServer.Close()
		stream := streams(t, &Server{Courier: &fakeCourier{}, Sessions: NewSessionLookup(httpServer.URL)})()
		resp := settingsSubmit(t, stream, "POST", "st", passwordChange)
		if resp.GetImmediateResponse().GetStatus().GetCode() != 502 || string(resp.GetImmediateResponse().GetBody()) != unavailableJSON {
			t.Fatalf("응답: %v", resp)
		}
	})
	t.Run("whoami가 기다리는 시간 상한을 넘으면 502로 답한다", func(t *testing.T) {
		kratos := &whoami{sessions: map[string]string{"st": recoverySession}, delay: 500 * time.Millisecond}
		httpServer := httptest.NewServer(kratos)
		t.Cleanup(httpServer.Close)
		lookup := NewSessionLookup(httpServer.URL)
		lookup.client.Timeout = 100 * time.Millisecond
		stream := streams(t, &Server{Courier: &fakeCourier{}, Sessions: lookup})()
		resp := settingsSubmit(t, stream, "POST", "st", passwordChange)
		if resp.GetImmediateResponse().GetStatus().GetCode() != 502 {
			t.Fatalf("응답: %v", resp)
		}
	})
	t.Run("whoami는 연결 3초·응답 헤더 15초, 합쳐 18초까지 기다린다", func(t *testing.T) {
		lookup := NewSessionLookup("http://127.0.0.1:4433")
		transport := lookup.client.Transport.(*http.Transport)
		if lookup.client.Timeout != 18*time.Second || transport.ResponseHeaderTimeout != 15*time.Second || lookup.url != "http://127.0.0.1:4433/sessions/whoami" {
			t.Fatalf("상한: %s, %s, %s", lookup.client.Timeout, transport.ResponseHeaderTimeout, lookup.url)
		}
	})
}

// newSettingsLimitStreams는 sessions로 답하는 whoami와 제출을 세는 Server를 띄우고, 그 Limiter의 시계를 돌려준다.
func newSettingsLimitStreams(t *testing.T, sessions map[string]string) (func() extprocv3.ExternalProcessor_ProcessClient, *clock) {
	t.Helper()
	l, c := newTestLimiter()
	return newSettingsServer(t, &whoami{sessions: sessions}, l), c
}

func TestProcessSettingsLimitNotCounted(t *testing.T) {
	t.Run("한도에 닿은 identity도 60초가 지나면, 그리고 다른 메서드면 넘긴다", func(t *testing.T) {
		stream, c := newSettingsLimitStreams(t, map[string]string{"st": recoverySession})
		for range 10 {
			settingsSubmit(t, stream(), "POST", "st", passwordChange)
		}
		assertPassed(t, settingsSubmit(t, stream(), "PUT", "st", passwordChange))
		c.t = c.t.Add(DefaultLimits.Window)
		assertPassed(t, settingsSubmit(t, stream(), "POST", "st", passwordChange))
	})
	t.Run("세션 규칙으로 거절한 설정 제출은 세지 않아 70번 거절한 뒤에도 넘긴다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"st": recoverySession, "pw": passwordSession})
		for range 70 {
			assertForbidden(t, settingsSubmit(t, stream(), "POST", "pw", passwordChange))
		}
		assertPassed(t, settingsSubmit(t, stream(), "POST", "st", passwordChange))
	})
	t.Run("본문의 표현으로 거절한 설정 제출은 세지 않는다", func(t *testing.T) {
		stream, _ := newSettingsLimitStreams(t, map[string]string{"st": recoverySession})
		for range 70 {
			assertUnreadableBody(t, settingsSubmit(t, stream(), "POST", "st", `{"method":"password","traits.name":"x"}`))
		}
		assertPassed(t, settingsSubmit(t, stream(), "POST", "st", passwordChange))
	})
}

func headerMapOf(resp *extprocv3.ProcessingResponse) *corev3.HeaderMap {
	return &corev3.HeaderMap{Headers: headerValues(resp)}
}
