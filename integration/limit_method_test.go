//go:build integration

package integration

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// loginBody는 i번째 요청의 로그인 제출 본문이다. 식별자별 요청 제한에 걸리지 않도록 요청마다 식별자를 바꾼다.
func loginBody(i int) string {
	return `{"method":"password","identifier":"member-` + strconv.Itoa(i) + `@example.com","password":"` + password + `"}`
}

// sendHTTP2는 HTTP/2(평문)로 Envoy에 요청하고 상태를 돌려준다.
func sendHTTP2(t *testing.T, method, path string, header http.Header, body string) int {
	t.Helper()
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	h2 := &http.Client{Transport: &http.Transport{Protocols: protocols}}
	t.Cleanup(h2.CloseIdleConnections)
	req, err := http.NewRequestWithContext(t.Context(), method, envoyURL+path, strings.NewReader(body))
	require.NoError(t, err)
	req.Header = header
	resp, err := h2.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	require.Equal(t, 2, resp.ProtoMajor, "HTTP/2 응답")
	return resp.StatusCode
}

func TestEnvoyWithPolicyRateLimitMethods(t *testing.T) {
	env := startPolicy(t)
	path := "/identity/self-service/login?flow=identity"

	t.Run("제출 경로의 HEAD, OPTIONS, PROPFIND, GET, POST는 같은 주소면 함께 세어 60번 남짓 넘긴 뒤 429로 답한다", func(t *testing.T) {
		from := "203.0.113.70"
		methods := []string{"HEAD", "OPTIONS", "PROPFIND", "GET", "POST"}
		passed := -1
		for i := range addressLimit + 10 {
			header := http.Header{"X-Forwarded-For": {from}, "Content-Type": {"application/json"}}
			resp := send(t, methods[i%len(methods)], path, header, loginBody(i))
			require.NoError(t, resp.err, "%d번째 응답", i+1)
			if resp.status == 429 {
				passed = i
				require.NotEmpty(t, resp.header.Get("Retry-After"), "%s 429 응답의 Retry-After", methods[i%len(methods)])
				break
			}
		}
		require.GreaterOrEqual(t, passed, addressLimit, "429 전에 넘긴 요청")
		require.LessOrEqual(t, passed, addressLimit+5, "429 전에 넘긴 요청")
		again := send(t, "POST", path, http.Header{"X-Forwarded-For": {from}, "Content-Type": {"application/json"}}, loginBody(-1))
		requireRateLimited(t, again)
		env.kratos.take()
	})
	t.Run("HTTP/2로 보낸 임의의 메서드도 같은 주소로 세어 60번 남짓 넘긴 뒤 GET도 429로 답한다", func(t *testing.T) {
		from := "203.0.113.71"
		passed := -1
		for i := range addressLimit + 10 {
			header := http.Header{"X-Forwarded-For": {from}, "Content-Type": {"application/json"}}
			if sendHTTP2(t, "QUERYX", path, header, loginBody(i)) == 429 {
				passed = i
				break
			}
		}
		require.GreaterOrEqual(t, passed, addressLimit, "429 전에 넘긴 요청")
		require.LessOrEqual(t, passed, addressLimit+5, "429 전에 넘긴 요청")
		again := send(t, "GET", path, http.Header{"X-Forwarded-For": {from}}, "")
		requireRateLimited(t, again)
		env.kratos.take()
	})
}
