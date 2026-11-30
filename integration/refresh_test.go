//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// formHeader는 토큰 엔드포인트 요청의 헤더다.
var formHeader = http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}

// code는 새 브라우저로 a의 인가 요청을 보내 identifier로 로그인하고(header는 로그인 제출에 붙인다) 받은 인가 코드다.
// a는 skip_consent 클라이언트여야 한다.
func (a authorization) code(t *testing.T, identifier string, header http.Header) string {
	t.Helper()
	b := newBrowser(t)
	return callback(t, b, redirected(t, b, a.consentLocation(t, b, identifier, header))).Get("code")
}

// refresh는 a의 클라이언트로 refreshToken을 토큰 엔드포인트에 제출한 응답이다.
func (a authorization) refresh(t *testing.T, refreshToken string) reply {
	t.Helper()
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "client_id": {a.clientID}}.Encode()
	return send(t, "POST", "/oauth2/token", formHeader, form)
}

// refreshed는 a.refresh의 200 응답에서 읽은 토큰이다. 액세스 토큰, ID 토큰, refreshToken과 다른 리프레시 토큰이 모두 있어야 한다.
func (a authorization) refreshed(t *testing.T, refreshToken string) tokens {
	t.Helper()
	resp := a.refresh(t, refreshToken)
	var out tokens
	require.NoError(t, resp.err, "갱신 응답 %d %s", resp.status, resp.body)
	require.Equal(t, 200, resp.status, "갱신 응답 %s", resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &out), "갱신 응답 %s", resp.body)
	require.NotEmpty(t, out.AccessToken, "갱신 응답 %s", resp.body)
	require.NotEmpty(t, out.IDToken, "갱신 응답 %s", resp.body)
	require.NotEmpty(t, out.RefreshToken, "갱신 응답 %s", resp.body)
	require.NotEqual(t, refreshToken, out.RefreshToken, "갱신 응답의 리프레시 토큰이 제출한 것과 같음")
	return out
}

// assertRefreshRefused는 resp가 status와 OAuth 2.0 오류 code의 응답이고 토큰이 없는지 검사한다.
func assertRefreshRefused(t *testing.T, resp reply, status int, code string) {
	t.Helper()
	var body map[string]any
	require.NoError(t, resp.err, "갱신 응답 %d %s", resp.status, resp.body)
	require.Equal(t, status, resp.status, "갱신 응답 %s", resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &body), "갱신 응답 %s", resp.body)
	require.Equal(t, code, body["error"], "갱신 응답 %s", resp.body)
	for _, name := range []string{"access_token", "id_token", "refresh_token"} {
		require.NotContains(t, body, name, "거부 응답에 %s가 있음: %s", name, resp.body)
	}
}

// kratosAdminDo는 Kratos 관리 API에 method path 요청을 body(비어 있지 않으면 JSON)와 함께 보내고 상태를 반환한다.
func kratosAdminDo(t *testing.T, method, path, body string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, kratosAdmin+path, strings.NewReader(body))
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestEnvoyWithHydraRefresh(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys := discovery(t)
	a := newAuthorization(t, true)
	email, id := newNamedMember(t, "회원")
	current := a.exchange(t, a.code(t, email, nil)).RefreshToken

	t.Run("회원의 리프레시 토큰으로 갱신하면 새 리프레시 토큰과 회원 클레임을 담은 액세스 토큰, ID 토큰을 받는다", func(t *testing.T) {
		got := a.refreshed(t, current)
		want := map[string]any{"schema_id": "default", "email": email, "email_verified": true, "name": "회원"}
		assertClaims(t, got.AccessToken, keys, id, want)
		assertClaims(t, got.IDToken, keys, id, want)
		current = got.RefreshToken
	})

	t.Run("Kratos 관리 API로 이름을 바꾼 뒤 갱신하면 새 액세스 토큰과 ID 토큰에 바뀐 이름이 담긴다", func(t *testing.T) {
		patch := `[{"op":"replace","path":"/traits/name","value":"새 이름"}]`
		require.Equal(t, 200, kratosAdminDo(t, "PATCH", "/admin/identities/"+id, patch), "이름 변경 응답")
		got := a.refreshed(t, current)
		want := map[string]any{"schema_id": "default", "email": email, "email_verified": true, "name": "새 이름"}
		assertClaims(t, got.AccessToken, keys, id, want)
		assertClaims(t, got.IDToken, keys, id, want)
		current = got.RefreshToken
	})

	t.Run("identity를 비활성으로 바꾼 뒤 갱신하면 403 access_denied로 거부되고, 다시 활성으로 바꾸면 같은 리프레시 토큰으로 갱신된다", func(t *testing.T) {
		for _, state := range []string{"inactive", "active"} {
			patch := `[{"op":"replace","path":"/state","value":"` + state + `"}]`
			require.Equal(t, 200, kratosAdminDo(t, "PATCH", "/admin/identities/"+id, patch), "state %s 변경 응답", state)
			if state == "inactive" {
				assertRefreshRefused(t, a.refresh(t, current), 403, "access_denied")
			}
		}
		current = a.refreshed(t, current).RefreshToken
	})

	t.Run("identity를 삭제한 뒤 갱신하면 토큰 엔드포인트가 403 access_denied로 응답하고 토큰을 발급하지 않는다", func(t *testing.T) {
		require.Equal(t, 204, kratosAdminDo(t, "DELETE", "/admin/identities/"+id, ""), "삭제 응답")
		resp := a.refresh(t, current)
		t.Logf("삭제 뒤 갱신 응답 %d %s", resp.status, resp.body)
		assertRefreshRefused(t, resp, 403, "access_denied")
	})
}

func TestEnvoyWithHydraRefreshGuest(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys := discovery(t)
	a := newAuthorization(t, true)
	handle := strconv.FormatInt(time.Now().UnixNano(), 36) + "@guest.invalid"
	guestID := newGuestIdentity(t, handle, "민수")

	t.Run("게스트의 리프레시 토큰으로 갱신하면 게스트 schema_id와 이름을 담고 email 없이 email_verified가 false인 토큰을 받는다", func(t *testing.T) {
		login := a.exchange(t, a.code(t, handle, http.Header{"X-Turnstile-Token": {"accept-refresh-" + handle}}))
		got := a.refreshed(t, login.RefreshToken)
		want := map[string]any{"schema_id": "guest", "email_verified": false, "name": "민수"}
		assertClaims(t, got.AccessToken, keys, guestID, want)
		assertClaims(t, got.IDToken, keys, guestID, want)
	})
}

// kratosStub는 Kratos 관리 API 자리에서 모든 요청에 delay를 기다린 뒤 503으로 답하고 받은 요청 수를 세는 서버다.
type kratosStub struct {
	delay    time.Duration
	requests atomic.Int64
}

func (k *kratosStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.requests.Add(1)
	select {
	case <-time.After(k.delay):
	case <-r.Context().Done():
		return
	}
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(w, `{}`)
}

// useKratosStub은 이후 승인 서비스가 Kratos 관리 API 대신 stub을 호출하게 한다. 테스트가 끝나면 되돌린다.
func useKratosStub(t *testing.T, stub *kratosStub) {
	t.Helper()
	lis := listen(t, 0)
	server := &http.Server{Handler: stub}
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(func() { _ = server.Close() })
	upstreams := consent.LocalUpstreams()
	upstreams.KratosAdmin = "http://" + lis.Addr().String()
	consentServer.useUpstreams("", upstreams)
	t.Cleanup(func() { consentServer.use("") })
}

func TestEnvoyWithHydraRefreshUnavailable(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	a := newAuthorization(t, true)
	email, _ := newNamedMember(t, "회원")
	current := a.exchange(t, a.code(t, email, nil)).RefreshToken

	for _, delay := range []time.Duration{0, consent.RefreshTimeout + 2*time.Second} {
		name := map[bool]string{true: "503으로 답하면", false: "RefreshTimeout 안에 답하지 않으면"}[delay == 0]
		t.Run("Kratos가 "+name+" 갱신은 Hydra가 훅을 세 번 호출한 뒤 500 server_error이고 토큰을 발급하지 않는다", func(t *testing.T) {
			stub := &kratosStub{delay: delay}
			useKratosStub(t, stub)
			start := time.Now()
			resp := a.refresh(t, current)
			t.Logf("갱신 응답 %d %s, 걸린 시간 %v, 훅 호출 %d회", resp.status, resp.body, time.Since(start), stub.requests.Load())
			assertRefreshRefused(t, resp, 500, "server_error")
			require.Equal(t, int64(3), stub.requests.Load(), "훅 호출 횟수")
		})
	}

	t.Run("Kratos에 다시 닿으면 거부되었던 리프레시 토큰으로 갱신된다", func(t *testing.T) {
		a.refreshed(t, current)
	})
}

func TestEnvoyWithHydraRefreshHookScope(t *testing.T) {
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	a := newAuthorization(t, true)
	email, id := newNamedMember(t, "회원")
	code := a.code(t, email, nil)

	t.Run("인가 코드 교환과 client_credentials 토큰 요청은 리프레시 토큰 훅을 호출하지 않는다", func(t *testing.T) {
		stub := &kratosStub{}
		useKratosStub(t, stub)
		a.exchange(t, code)
		clientID, secret := newCredentialsClient(t)
		credentialsToken(t, clientID, secret, "")
		require.Zero(t, stub.requests.Load(), "훅 호출 횟수")
	})

	t.Run("승인 서비스는 RefreshHookPath의 POST에 현재 클레임으로 답하지만, 공개 리스너로 보낸 같은 요청은 Hydra가 404로 답한다", func(t *testing.T) {
		body := `{"subject":"` + id + `"}`
		address := "http://" + net.JoinHostPort(layout.ConsentHost, strconv.Itoa(layout.ConsentPort)) + layout.RefreshHookPath
		req, err := http.NewRequestWithContext(t.Context(), "POST", address, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		require.NoError(t, err)
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		public := send(t, "POST", layout.RefreshHookPath, http.Header{"Content-Type": {"application/json"}}, body)
		require.Equal(t, 200, resp.StatusCode, "승인 서비스 %s, 공개 리스너 %d %s", data, public.status, public.body)
		require.Contains(t, string(data), `"session"`)
		require.Equal(t, 404, public.status, "공개 리스너 응답 %s", public.body)
		require.NotContains(t, public.body, `"session"`)
	})
}
