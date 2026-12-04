//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// startLogoutHydra는 policy 서비스와 인가 서비스를 띄우고, Hydra가 게시한 키와 로그아웃 테스트 클라이언트의 인가 요청을 반환한다.
func startLogoutHydra(t *testing.T) (keys []map[string]any, a authorization) {
	t.Helper()
	startKratosPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys = discovery(t)
	return keys, newLogoutAuthorization(t)
}

// signIn은 b로 a의 인가 요청을 보내 signInFrom으로 따라간다.
func (a authorization) signIn(t *testing.T, b *browser, identifier string) (rounds int, query url.Values) {
	t.Helper()
	return signInFrom(t, b, a.url(), identifier)
}

// signInFrom은 b로 address부터 리다이렉트를 따라가며, Hydra가 로그인 화면으로 보낼 때마다 그 login_challenge로 identifier의
// 브라우저 로그인을 마친다. 클라이언트의 redirect_uri에 닿으면 로그인한 횟수와 redirect_uri의 쿼리 문자열을 반환한다.
func signInFrom(t *testing.T, b *browser, address, identifier string) (rounds int, query url.Values) {
	t.Helper()
	for range 10 {
		location := redirected(t, b, address)
		u, err := url.Parse(location)
		require.NoError(t, err, "Location %q", location)
		if strings.HasPrefix(location, hydraCallback+"?") {
			return rounds, u.Query()
		}
		address = location
		if challenge := u.Query().Get("login_challenge"); challenge != "" {
			rounds++
			address = locationChange(t, browserLogin(t, b, challenge, identifier, nil))
		}
	}
	require.FailNow(t, "리다이렉트를 10번 따라가도 redirect_uri에 닿지 않음")
	return 0, nil
}

// whoami는 b가 가진 Kratos 세션 쿠키로 보낸 whoami 응답의 상태다.
func (b *browser) whoami(t *testing.T) int {
	t.Helper()
	return b.do(t, "GET", envoyURL+"/identity/sessions/whoami", http.Header{"Accept": {"application/json"}}, "").status
}

// waitKratosSignedOut은 b의 whoami가 401이 될 때까지 5초 동안 기다리고 걸린 시간을 반환한다.
func waitKratosSignedOut(t *testing.T, b *browser) time.Duration {
	t.Helper()
	start := time.Now()
	for b.whoami(t) != 401 {
		require.Less(t, time.Since(start), 5*time.Second, "5초 안에 Kratos 세션이 끝나지 않음")
		time.Sleep(20 * time.Millisecond)
	}
	return time.Since(start)
}

// kratosLogout은 b로 Kratos 브라우저 로그아웃을 마친다.
func kratosLogout(t *testing.T, b *browser) {
	t.Helper()
	accept := http.Header{"Accept": {"application/json"}}
	resp := b.do(t, "GET", envoyURL+"/identity/self-service/logout/browser", accept, "")
	var logout struct {
		URL string `json:"logout_url"`
	}
	require.Equal(t, 200, resp.status, "로그아웃 URL 응답 %s", resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &logout), "로그아웃 URL 응답 %s", resp.body)
	done := b.do(t, "GET", logout.URL, accept, "")
	require.Equal(t, 204, done.status, "로그아웃 응답 %s", done.body)
}
