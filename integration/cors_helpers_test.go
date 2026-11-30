//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// 허용한 출처(features.env의 CORS_ALLOWED_ORIGINS 첫 항목)와 허용하지 않은 출처.
var (
	allowedOrigin = strings.Split(envvar.CORSAllowedOrigins.Value(), ",")[0]
	otherOrigin   = "https://other.example.com"
)

// preflight는 origin의 사전 요청(OPTIONS)을 path로 보낸다.
func preflight(t *testing.T, path, origin string) reply {
	t.Helper()
	return send(t, "OPTIONS", path, http.Header{
		"Origin":                         {origin},
		"Access-Control-Request-Method":  {"POST"},
		"Access-Control-Request-Headers": {"content-type,x-session-token,x-turnstile-token"},
	}, "")
}

// withOrigin은 Origin을 붙인 요청 헤더다.
func withOrigin(origin string, header http.Header) http.Header {
	header = header.Clone()
	if header == nil {
		header = http.Header{}
	}
	if origin != "" {
		header.Set("Origin", origin)
	}
	return header
}

// assertCORS는 resp에 allowedOrigin과 자격 증명을 허용하는 CORS 응답 헤더가 있는지 검사한다.
func assertCORS(t *testing.T, resp reply) {
	t.Helper()
	require.NoError(t, resp.err, "응답 %d %v", resp.status, resp.header)
	require.Equal(t, allowedOrigin, resp.header.Get("Access-Control-Allow-Origin"), "응답 %d %v", resp.status, resp.header)
	require.Equal(t, "retry-after", resp.header.Get("Access-Control-Expose-Headers"), "응답 %d %v", resp.status, resp.header)
	require.Equal(t, "true", resp.header.Get("Access-Control-Allow-Credentials"), "응답 %d %v", resp.status, resp.header)
}

// assertNoCORS는 resp에 CORS 응답 헤더가 하나도 없는지 검사한다.
func assertNoCORS(t *testing.T, resp reply) {
	t.Helper()
	for name := range resp.header {
		require.False(t, strings.HasPrefix(strings.ToLower(name), "access-control-"), "응답 %d에 %s 헤더가 있음: %v", resp.status, name, resp.header)
	}
}
