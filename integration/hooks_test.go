//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// hookPort는 테스트가 기록용 애플리케이션 훅 서버를 띄우는 포트다(features.env의 KRATOS_HOOK_URL).
const hookPort = 9200

// hookCall은 기록용 훅 서버가 받은 요청이다.
type hookCall struct {
	path, key string
	body      map[string]any
}

// hookServer는 애플리케이션 훅 자리의 서버다. 받은 요청을 기록하고, traits.name이 "거부"이면 403과 Kratos 메시지 형식의
// 본문으로 거부한다.
type hookServer struct {
	mu    sync.Mutex
	calls []hookCall
}

func (h *hookServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	h.mu.Lock()
	h.calls = append(h.calls, hookCall{r.URL.Path, r.Header.Get("Authorization"), body})
	h.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if traits, _ := body["traits"].(map[string]any); traits["name"] == "거부" {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"messages":[{"instance_ptr":"#/","messages":[{"id":4000001,"text":"refused by hook","type":"error","context":{}}]}]}`))
		return
	}
	_, _ = w.Write([]byte(`{}`))
}

// take는 지금까지 받은 요청을 돌려주고 비운다.
func (h *hookServer) take() []hookCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	got := h.calls
	h.calls = nil
	return got
}

// startHooks는 127.0.0.1:hookPort에 기록용 훅 서버를 띄운다. 테스트가 끝나면 닫는다.
func startHooks(t *testing.T) *hookServer {
	t.Helper()
	h := &hookServer{}
	lis := listen(t, hookPort)
	server := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(func() { _ = server.Close() })
	return h
}

// guestLogin은 handle의 게스트로 Envoy를 거쳐 로그인하고 세션 토큰을 반환한다.
func guestLogin(t *testing.T, handle string) string {
	t.Helper()
	resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-" + handle + time.Now().String()}},
		`{"method":"password","identifier":"`+handle+`","password":"`+password+`"}`)
	token := sessionToken(resp.body)
	require.Equal(t, 200, resp.status, "게스트 로그인 응답: %s", resp.body)
	require.NotEmpty(t, token, "게스트 로그인 응답: %s", resp.body)
	return token
}

// rename은 게스트 세션 token으로 이름을 name으로 바꾸는 설정 변경을 Envoy로 제출한다.
func rename(t *testing.T, token, handle, name string) reply {
	t.Helper()
	return submit(t, "/identity/self-service/settings?flow="+newSettingsFlow(t, token),
		http.Header{"X-Session-Token": {token}, "X-Turnstile-Token": {"accept-rename-" + name + time.Now().String()}},
		`{"method":"profile","traits":{"handle":"`+handle+`","name":"`+name+`"}}`)
}

func TestEnvoyWithFeaturesKratosHooks(t *testing.T) {
	startKratosPolicy(t)
	hooks := startHooks(t)
	handle := uniqueHandle("hook")
	guestID := newGuestIdentity(t, handle, "민수")

	var token string
	t.Run("게스트 로그인은 Authorization 헤더와 identity_id, schema_id 본문으로 /hooks/login을 호출한다", func(t *testing.T) {
		token = guestLogin(t, handle)
		got := hooks.take()
		require.Len(t, got, 1, "훅 요청")
		require.Equal(t, "/hooks/login", got[0].path, "훅 요청 %+v", got)
		require.Equal(t, "Bearer integration-hook-key", got[0].key, "훅 요청 %+v", got)
		require.Equal(t, guestID, got[0].body["identity_id"], "훅 요청 %+v", got)
		require.Equal(t, "guest", got[0].body["schema_id"], "훅 요청 %+v", got)
		require.Len(t, got[0].body, 2, "훅 요청 본문")
	})

	t.Run("게스트 세션의 이름 변경은 바뀐 traits로 /hooks/settings/profile을 호출하고 훅이 허용하면 저장된다", func(t *testing.T) {
		resp := rename(t, token, handle, "철수")
		got := hooks.take()
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
		require.Equal(t, 200, resp.status, "설정 응답 %s, 훅 요청 %+v", resp.body, got)
		require.Len(t, got, 1, "훅 요청")
		require.Equal(t, "/hooks/settings/profile", got[0].path, "훅 요청 %+v", got)
		require.Equal(t, "Bearer integration-hook-key", got[0].key, "훅 요청 %+v", got)
		require.Equal(t, guestID, got[0].body["identity_id"], "훅 요청 %+v", got)
		require.Equal(t, "guest", got[0].body["schema_id"], "훅 요청 %+v", got)
		require.Equal(t, "철수", got[0].body["traits"].(map[string]any)["name"], "훅 요청 %+v", got)
		require.Equal(t, handle, got[0].body["traits"].(map[string]any)["handle"], "훅 요청 %+v", got)
		require.Contains(t, whoami.body, `"name":"철수"`)
	})

	t.Run("훅이 거부한 이름 변경은 훅의 메시지 id로 거부되고 저장되지 않는다", func(t *testing.T) {
		resp := rename(t, token, handle, "거부")
		got := hooks.take()
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
		t.Logf("설정 응답 %d %s", resp.status, resp.body)
		require.NotEqual(t, 200, resp.status, "설정 응답 %s, 훅 요청 %+v", resp.body, got)
		require.Contains(t, resp.body, `"id":4000001`, "훅 요청 %+v", got)
		require.Len(t, got, 1, "훅 요청")
		require.Contains(t, whoami.body, `"name":"철수"`)
	})

	t.Run("회원의 로그인은 훅을 호출하지 않고, 이메일 인증 전 로그인은 계속 403 session_verified_address_required로 응답한다", func(t *testing.T) {
		email := newMember(t, password)
		loginToken(t, email)
		unverified := memberEmail()
		register(t, unverified, password)
		resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
			`{"method":"password","identifier":"`+unverified+`","password":"`+password+`"}`)
		verificationRequired(t, resp)
		require.Empty(t, hooks.take(), "훅 요청")
	})
}

func TestEnvoyWithKratosHooksDisabled(t *testing.T) {
	startKratosPolicy(t)
	hooks := startHooks(t)
	handle := uniqueHandle("nohook")
	newGuestIdentity(t, handle, "민수")

	t.Run("KRATOS_HOOK_URL을 설정하지 않으면 게스트 로그인과 이름 변경에 훅을 호출하지 않는다", func(t *testing.T) {
		token := guestLogin(t, handle)
		resp := rename(t, token, handle, "거부")
		require.Equal(t, 200, resp.status, "설정 응답 %s", resp.body)
		require.Empty(t, hooks.take(), "훅 요청")
	})
}
