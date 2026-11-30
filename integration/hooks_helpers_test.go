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
