//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// tokenEndpoint는 Hydra 토큰 엔드포인트 자리다. 요청마다 tok-<번호>를 expiresIn초 유효한 토큰으로 발급하고 받은 요청의 폼을
// 기록한다.
type tokenEndpoint struct {
	mu        sync.Mutex
	issued    int
	forms     []url.Values
	basic     []bool
	expiresIn int
}

func (e *tokenEndpoint) serve(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	_, _, basic := r.BasicAuth()
	e.mu.Lock()
	e.issued++
	n := e.issued
	e.forms = append(e.forms, r.PostForm)
	e.basic = append(e.basic, basic)
	e.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"access_token":"tok-` + strconv.Itoa(n) + `","token_type":"bearer","expires_in":` + strconv.Itoa(e.expiresIn) + `}`))
}

// count는 지금까지 발급한 토큰 수다.
func (e *tokenEndpoint) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.issued
}

// clientRegistry는 Hydra 관리 API의 클라이언트 등록 자리다. 받은 요청을 "메서드 경로"로, POST 본문을 그대로 기록하고 DELETE에
// 204, POST에 201로 응답한다.
type clientRegistry struct {
	mu      sync.Mutex
	calls   []string
	created []string
}

func (c *clientRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c.mu.Lock()
	c.calls = append(c.calls, r.Method+" "+r.URL.Path)
	if r.Method == http.MethodPost {
		c.created = append(c.created, string(body))
	}
	c.mu.Unlock()
	if r.Method == http.MethodPost {
		w.WriteHeader(http.StatusCreated)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// take는 지금까지 받은 요청을 돌려주고 비운다.
func (c *clientRegistry) take() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	got := c.calls
	c.calls = nil
	return got
}

// hookAttempt는 Kratos 자리에서 훅 리스너로 보낸 로그인 훅 요청 하나의 결과다. key는 애플리케이션이 받은 Authorization이고,
// 애플리케이션이 요청을 받지 않았으면 비어 있다.
type hookAttempt struct {
	status int
	key    string
}

// postHook은 Kratos처럼 훅 리스너의 /login에 POST하고, 응답 상태와 애플리케이션이 받은 Authorization 값을 돌려준다.
func postHook(t *testing.T, hooks *hookServer) hookAttempt {
	t.Helper()
	status := hookListenerStatus(t, "POST", "/login", http.Header{"Content-Type": {"application/json"}})
	got := hooks.take()
	a := hookAttempt{status: status}
	if len(got) > 0 {
		a.key = got[len(got)-1].key
	}
	return a
}

// hookClientEntry는 config가 쓴 훅 클라이언트 파일에 든 클라이언트 하나의 JSON이다.
func hookClientEntry(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(layout.HookClientDir + "/" + layout.HookClientFile)
	require.NoError(t, err)
	var clients []json.RawMessage
	require.NoError(t, json.Unmarshal(data, &clients))
	require.Len(t, clients, 1)
	return string(clients[0])
}

func TestEnvoyWithFeaturesPolicyHookToken(t *testing.T) {
	env := startPolicy(t)
	hooks := startHooks(t)
	registry := &clientRegistry{}
	serve(t, layout.HydraAdminPort, registry)
	endpoint := &tokenEndpoint{expiresIn: 6}
	lifetime := time.Duration(endpoint.expiresIn) * time.Second
	renewAfter := lifetime - min(layout.HookTokenRenewBefore, lifetime/2)
	handler := http.HandlerFunc(endpoint.serve)
	env.hydra.token.Store(&handler)

	t.Run("훅 요청이 없으면 Envoy가 hook-client를 검사해도 Hydra에 클라이언트 등록이나 토큰을 요청하지 않는다", func(t *testing.T) {
		waitForHealth(t, http.StatusOK, 30*time.Second)
		time.Sleep(layout.HealthCheckInterval*layout.HealthCheckHealthyAt + time.Second)
		require.Empty(t, registry.take(), "Hydra 관리 API가 받은 요청")
		require.Zero(t, endpoint.count(), "토큰 요청 수")
	})
	first := time.Now()
	t.Run("첫 훅 요청에서 같은 id의 클라이언트를 지우고 config가 쓴 클라이언트를 등록한 뒤 토큰을 한 번 받아 Authorization에 넣는다", func(t *testing.T) {
		a := postHook(t, hooks)
		require.Equal(t, hookAttempt{status: http.StatusOK, key: "Bearer tok-1"}, a)
		require.Equal(t, []string{"DELETE /admin/clients/" + envvar.KratosHookClientID.Value(), "POST /admin/clients"}, registry.take())
		require.JSONEq(t, hookClientEntry(t), registry.created[0])
		require.Equal(t, 1, endpoint.count())
	})
	t.Run("토큰 요청은 client_secret_post로 client_id, client_secret, audience를 폼으로 보낸다", func(t *testing.T) {
		endpoint.mu.Lock()
		form, basic := endpoint.forms[0], endpoint.basic[0]
		endpoint.mu.Unlock()
		require.Equal(t, "client_credentials", form.Get("grant_type"))
		require.Equal(t, envvar.KratosHookClientID.Value(), form.Get("client_id"))
		require.Equal(t, envvar.KratosHookAudience.Value(), form.Get("audience"))
		require.Len(t, form.Get("client_secret"), 43)
		require.Empty(t, form.Get("scope"))
		require.False(t, basic, "Basic 인증 헤더")
	})
	t.Run("갱신 시점 전의 훅 요청은 받아 둔 토큰을 다시 쓴다", func(t *testing.T) {
		for range 5 {
			require.Equal(t, hookAttempt{status: http.StatusOK, key: "Bearer tok-1"}, postHook(t, hooks))
		}
		require.Less(t, time.Since(first), renewAfter, "갱신 시점 전에 보낸 요청")
		require.Equal(t, 1, endpoint.count())
		require.Empty(t, registry.take())
	})
	t.Run("갱신 시점이 지나면 다음 훅 요청이 새 토큰을 받고 클라이언트는 다시 등록하지 않는다", func(t *testing.T) {
		time.Sleep(time.Until(first.Add(renewAfter + 500*time.Millisecond)))
		require.Equal(t, hookAttempt{status: http.StatusOK, key: "Bearer tok-2"}, postHook(t, hooks))
		require.Equal(t, 2, endpoint.count())
		require.Empty(t, registry.take())
	})
	testHookTokenOutages(t, env, hooks, registry, renewAfter)
}

// testHookTokenOutages는 Hydra 자리의 서버를 닫았을 때와 hook-client를 멈췄을 때 훅 요청을 애플리케이션에 전달하지 않는지,
// 다시 띄우면 다음 훅 요청이 토큰을 받는지 확인한다. 끝나면 Envoy가 두 대상을 다시 정상으로 볼 때까지 기다린다.
func testHookTokenOutages(t *testing.T, env *policyEnv, hooks *hookServer, registry *clientRegistry, renewAfter time.Duration) {
	t.Helper()
	t.Run("Hydra에 연결할 수 없으면 훅 요청을 애플리케이션에 전달하지 않고 401로 응답한다", func(t *testing.T) {
		require.NoError(t, env.hydraServer.Close())
		time.Sleep(renewAfter + 500*time.Millisecond)
		require.Equal(t, hookAttempt{status: http.StatusUnauthorized}, postHook(t, hooks))
	})
	parent := t
	t.Run("Hydra가 다시 응답하면 다음 훅 요청이 토큰을 받는다", func(t *testing.T) {
		// 이 테스트가 끝날 때까지 둔다
		env.hydraServer = serve(parent, layout.HydraPort, env.hydra)
		require.Equal(t, hookAttempt{status: http.StatusOK, key: "Bearer tok-3"}, postHook(t, hooks))
		require.Empty(t, registry.take())
	})
	t.Run("hook-client가 멈추면 훅 요청을 애플리케이션에 전달하지 않고 500으로 응답한다", func(t *testing.T) {
		env.hookClient.Stop()
		require.Equal(t, hookAttempt{status: http.StatusInternalServerError}, postHook(t, hooks))
		env.hookClient = startHookClient(parent)
	})
	// 다음 테스트를 위해 Envoy가 다시 연 Hydra 자리와 hook-client를 정상으로 볼 때까지 기다린다
	waitForHealth(t, http.StatusOK, 15*time.Second)
}
