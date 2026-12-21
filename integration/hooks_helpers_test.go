//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/extproc/hooktoken"
)

// hookPort는 테스트가 기록용 애플리케이션 훅 서버를 띄우는 포트다(features.env의 KRATOS_HOOK_URL).
const hookPort = 9200

// hookCall은 기록용 훅 서버가 받은 요청이다.
type hookCall struct {
	method, path, host, key string
	body                    map[string]any
	at                      time.Time
}

// refusal은 Kratos 메시지 형식의 거부 본문이다.
const refusal = `{"messages":[{"instance_ptr":"#/","messages":[{"id":4000001,"text":"refused by hook","type":"error","context":{}}]}]}`

// hookReply는 기록용 훅 서버의 응답 하나다. delay만큼 기다린 뒤 status와 body로 응답한다. status가 204가 아니고 body가 비어 있으면
// 본문 없이 응답한다.
type hookReply struct {
	status int
	body   string
	delay  time.Duration
}

// hookReplies는 설정 변경 훅의 traits.name마다 기록용 훅 서버의 응답이다. 그 밖의 이름과 로그인 훅에는 200 {}로 응답한다.
var hookReplies = map[string]hookReply{
	"거부":        {status: http.StatusForbidden, body: refusal},
	"거부-400":    {status: http.StatusBadRequest, body: refusal},
	"거부-422":    {status: http.StatusUnprocessableEntity, body: refusal},
	"허용-204":    {status: http.StatusNoContent},
	"본문 없음":     {status: http.StatusOK},
	"JSON 아님":   {status: http.StatusOK, body: "not json"},
	"메시지 없는 거부": {status: http.StatusForbidden, body: `{}`},
	"오류-500":    {status: http.StatusInternalServerError, body: `{}`},
	"느림":        {status: http.StatusOK, body: `{}`, delay: 12 * time.Second},
}

// hookServer는 애플리케이션 훅 자리의 서버다. 받은 요청을 기록하고 hookReplies대로 응답한다. loginReplies에 identity_id가 있으면
// 로그인 훅에 그 응답을 한다.
type hookServer struct {
	mu           sync.Mutex
	calls        []hookCall
	loginReplies map[string]hookReply
}

func (h *hookServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	h.mu.Lock()
	h.calls = append(h.calls, hookCall{r.Method, r.URL.RequestURI(), r.Host, r.Header.Get("Authorization"), body, time.Now()})
	reply, ok := h.loginReplies[stringValue(body["identity_id"])]
	h.mu.Unlock()
	if traits, _ := body["traits"].(map[string]any); !ok {
		reply, ok = hookReplies[stringValue(traits["name"])]
	}
	if !ok {
		reply = hookReply{status: http.StatusOK, body: `{}`}
	}
	time.Sleep(reply.delay)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(reply.status)
	_, _ = w.Write([]byte(reply.body))
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

// take는 지금까지 받은 요청을 돌려주고 비운다.
func (h *hookServer) take() []hookCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	got := h.calls
	h.calls = nil
	return got
}

// replyToLogin은 identityID의 로그인 훅에 reply로 응답하게 한다.
func (h *hookServer) replyToLogin(identityID string, reply hookReply) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.loginReplies == nil {
		h.loginReplies = map[string]hookReply{}
	}
	h.loginReplies[identityID] = reply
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
	resp := guestLoginReply(t, handle)
	token := sessionToken(resp.body)
	require.Equal(t, 200, resp.status, "게스트 로그인 응답: %s", resp.body)
	require.NotEmpty(t, token, "게스트 로그인 응답: %s", resp.body)
	return token
}

// guestLoginReply는 handle의 게스트로 Envoy를 거쳐 로그인한 응답이다.
func guestLoginReply(t *testing.T, handle string) reply {
	t.Helper()
	return submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), http.Header{"X-Turnstile-Token": {"accept-" + handle + time.Now().String()}},
		`{"method":"password","identifier":"`+handle+`","password":"`+password+`"}`)
}

// rename은 게스트 세션 token으로 이름을 name으로 바꾸는 설정 변경을 Envoy로 제출한다.
func rename(t *testing.T, token, handle, name string) reply {
	t.Helper()
	return submit(t, "/identity/self-service/settings?flow="+newSettingsFlow(t, token),
		http.Header{"X-Session-Token": {token}, "X-Turnstile-Token": {"accept-rename-" + name + time.Now().String()}},
		`{"method":"profile","traits":{"handle":"`+handle+`","name":"`+name+`"}}`)
}

// currentName은 게스트 세션 token의 이름이다.
func currentName(t *testing.T, token string) string {
	t.Helper()
	resp := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "")
	var session struct {
		Identity struct {
			Traits struct{ Name string } `json:"traits"`
		} `json:"identity"`
	}
	require.NoError(t, json.Unmarshal([]byte(resp.body), &session), "세션 응답 %s", resp.body)
	return session.Identity.Traits.Name
}

// hookListenerURL은 Kratos가 훅 요청을 보내는 Envoy 훅 리스너의 주소다.
var hookListenerURL = "http://" + net.JoinHostPort(layout.KratosHookListenHost, strconv.Itoa(layout.KratosHookListenPort))

// startHookClient는 config가 쓴 훅 클라이언트 파일로 hook-client를 layout.HookClientPort에 띄운다. 테스트가 끝나면 멈춘다.
func startHookClient(t *testing.T) *grpc.Server {
	t.Helper()
	file, err := os.ReadFile(filepath.Join(layout.HookClientDir, layout.HookClientFile))
	require.NoError(t, err)
	tokens, err := hooktoken.New(file, hooktoken.LocalHydra())
	require.NoError(t, err)
	server := hooktoken.NewGRPCServer(tokens)
	lis := listen(t, layout.HookClientPort)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)
	return server
}

// hookListenerStatus는 훅 리스너에 직접 보낸 요청의 응답 상태다. 연결할 수 없으면 0이다.
func hookListenerStatus(t *testing.T, method, path string, header http.Header) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, hookListenerURL+path, strings.NewReader("{}"))
	require.NoError(t, err)
	if header != nil {
		req.Header = header
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}
