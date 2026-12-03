//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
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

// hookAttempt는 Kratos 자리에서 훅 리스너로 보낸 로그인 훅 요청 하나의 결과다.
type hookAttempt struct {
	at     time.Time
	status int
	key    string
}

// postHook은 Kratos처럼 훅 리스너의 /login에 POST하고, 응답 상태와 애플리케이션이 받은 Authorization 값을 돌려준다.
func postHook(t *testing.T, hooks *hookServer) hookAttempt {
	t.Helper()
	at := time.Now()
	status := hookListenerStatus(t, "POST", "/login", http.Header{"Content-Type": {"application/json"}})
	got := hooks.take()
	a := hookAttempt{at: at, status: status}
	if len(got) > 0 {
		a.key = got[len(got)-1].key
	}
	return a
}

// postHookUntil은 pred가 참인 결과가 나올 때까지 interval마다 postHook을 보내고 그동안의 결과를 모두 돌려준다. limit 안에 나오지
// 않으면 실패한다.
func postHookUntil(t *testing.T, hooks *hookServer, limit time.Duration, pred func(hookAttempt) bool) []hookAttempt {
	t.Helper()
	var attempts []hookAttempt
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		a := postHook(t, hooks)
		attempts = append(attempts, a)
		if pred(a) {
			return attempts
		}
		time.Sleep(100 * time.Millisecond)
	}
	require.Failf(t, "기다린 결과가 나오지 않음", "%v 동안의 결과 %+v", limit, attempts)
	return nil
}

func TestEnvoyWithFeaturesPolicyHookToken(t *testing.T) {
	env := startPolicy(t)
	hooks := startHooks(t)
	endpoint := &tokenEndpoint{expiresIn: 6}

	t.Run("토큰 엔드포인트가 토큰을 주지 않는 동안 훅 요청은 애플리케이션에 전달하지 않고 401로 응답한다", func(t *testing.T) {
		require.Equal(t, http.StatusUnauthorized, hookListenerStatus(t, "POST", "/login", nil))
		require.Empty(t, hooks.take(), "애플리케이션이 받은 요청")
	})
	t.Run("토큰 엔드포인트가 응답하면 1초 남짓 안에 토큰을 받아 Authorization에 넣는다", func(t *testing.T) {
		handler := http.HandlerFunc(endpoint.serve)
		start := time.Now()
		env.hydra.token.Store(&handler)
		attempts := postHookUntil(t, hooks, 5*time.Second, func(a hookAttempt) bool { return a.status == http.StatusOK })
		last := attempts[len(attempts)-1]
		t.Logf("토큰 엔드포인트를 연 뒤 첫 성공까지 %v", last.at.Sub(start))
		require.Equal(t, "Bearer tok-1", last.key)
		require.Less(t, last.at.Sub(start), layout.HookTokenRetryInterval+time.Second)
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
	t.Run("유효 시간의 절반이 지나면 새 토큰을 받고, 그동안 모든 훅 요청에 만료 전 토큰이 들어간다", func(t *testing.T) {
		testHookTokenRenewal(t, hooks)
	})
	t.Run("토큰 엔드포인트에 연결할 수 없으면 받아 둔 토큰을 만료까지 쓰고, 만료 뒤에는 401로 응답한다", func(t *testing.T) {
		testHookTokenEndpointClosed(t, env, hooks, endpoint.expiresIn)
	})
	parent := t
	t.Run("토큰 엔드포인트가 다시 응답하면 Envoy를 다시 시작하지 않아도 1초 남짓 안에 새 토큰을 받는다", func(t *testing.T) {
		start := time.Now()
		// 이 테스트가 끝날 때까지 둔다
		env.hydraServer = serve(parent, layout.HydraPort, env.hydra)
		attempts := postHookUntil(t, hooks, 5*time.Second, func(a hookAttempt) bool { return a.status == http.StatusOK })
		last := attempts[len(attempts)-1]
		t.Logf("다시 연 뒤 첫 성공까지 %v, 토큰 %s", last.at.Sub(start), last.key)
		require.Less(t, last.at.Sub(start), layout.HookTokenRetryInterval+time.Second)
	})
	// 다음 테스트를 위해 Envoy가 다시 연 Hydra 자리를 정상으로 볼 때까지 기다린다
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if resp := send(t, "GET", layout.HealthPath, nil, ""); resp.err == nil && resp.status == http.StatusOK {
			return
		}
	}
	require.Fail(t, "/healthz가 200으로 돌아오지 않음")
}

// testHookTokenRenewal은 8초 동안 0.25초마다 훅 요청을 보내 모두 성공하고 토큰이 세 번 이상 바뀌는지 확인한다(유효 시간 6초).
func testHookTokenRenewal(t *testing.T, hooks *hookServer) {
	t.Helper()
	var attempts []hookAttempt
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
		attempts = append(attempts, postHook(t, hooks))
	}
	keys := map[string]time.Time{}
	for _, a := range attempts {
		require.Equal(t, http.StatusOK, a.status, "결과 %+v", attempts)
		if _, ok := keys[a.key]; !ok {
			keys[a.key] = a.at
		}
	}
	t.Logf("받은 토큰과 처음 쓰인 시각: %v", keys)
	require.GreaterOrEqual(t, len(keys), 3, "8초 동안 쓰인 토큰(유효 시간 6초)")
}

// testHookTokenEndpointClosed는 토큰 엔드포인트 자리의 서버를 닫은 뒤 훅 요청이 마지막 토큰의 유효 시간(expiresIn초) 동안 성공하고 그 뒤
// 401로 바뀌는지 확인한다.
func testHookTokenEndpointClosed(t *testing.T, env *policyEnv, hooks *hookServer, expiresIn int) {
	t.Helper()
	require.NoError(t, env.hydraServer.Close())
	closed := time.Now()
	attempts := postHookUntil(t, hooks, 10*time.Second, func(a hookAttempt) bool { return a.status == http.StatusUnauthorized })
	ok := attempts[:len(attempts)-1]
	require.NotEmpty(t, ok, "닫은 뒤 바로 보낸 요청")
	for _, a := range ok {
		assert.Equal(t, http.StatusOK, a.status, "결과 %+v", attempts)
	}
	t.Logf("연결할 수 없게 된 뒤 마지막 성공까지 %v, 첫 401까지 %v", ok[len(ok)-1].at.Sub(closed), attempts[len(attempts)-1].at.Sub(closed))
	limit := time.Duration(expiresIn)*time.Second + layout.HookTokenRetryInterval + time.Second
	require.Less(t, attempts[len(attempts)-1].at.Sub(closed), limit)
}
