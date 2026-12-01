//go:build integration

package integration

import (
	"net/http"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// identifierLimit은 test.env가 정하지 않아 쓰는 RATE_LIMIT_PER_IDENTIFIER의 기본값이다.
const identifierLimit = 5

// loginAs는 ip에서 identifier로 로그인 제출 하나를 보낸다.
func loginAs(t *testing.T, path, ip, identifier string) reply {
	t.Helper()
	return send(t, "POST", path, http.Header{"Content-Type": {"application/json"}, "X-Forwarded-For": {ip}},
		`{"method":"password","identifier":"`+identifier+`","password":"x"}`)
}

func TestEnvoyWithPolicyIdentifierLimit(t *testing.T) {
	env := startPolicy(t)
	identifier := "limit-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"

	t.Run("같은 식별자의 로그인 제출은 클라이언트 주소와 표기가 달라도 함께 세어 6번째는 Envoy가 429로 답한다", func(t *testing.T) {
		for i := range identifierLimit {
			resp := loginAs(t, "/identity/self-service/login?flow=a", "203.0.113."+strconv.Itoa(100+i), identifier)
			require.Equal(t, 200, resp.status, "%d번째 응답: %+v", i+1, resp)
		}
		got := env.kratos.take()
		require.Len(t, got, identifierLimit, "Kratos가 받은 요청")
		key := regexp.MustCompile(`^[0-9a-f]{64}$`)
		for _, r := range got {
			for name, values := range r.header {
				for _, v := range values {
					require.NotRegexp(t, key, v, "Kratos가 받은 %s 헤더", name)
				}
			}
		}
		resp := loginAs(t, "/identity/Self-Service/Login/?flow=b", "198.51.100.200", " "+identifier+" ")
		requireRateLimited(t, resp)
		require.Empty(t, env.kratos.take(), "Kratos가 받은 요청")
	})
	t.Run("한도에 닿은 식별자와 다른 식별자, 다른 제출 경로의 제출은 넘긴다", func(t *testing.T) {
		other := loginAs(t, "/identity/self-service/login?flow=a", "203.0.113.100", "other-"+identifier)
		require.Equal(t, 200, other.status, "다른 식별자의 응답: %+v", other)
		recovery := send(t, "POST", "/identity/self-service/recovery?flow=a", http.Header{"Content-Type": {"application/json"}},
			`{"method":"code","email":"`+identifier+`"}`)
		require.Equal(t, 200, recovery.status, "복구 제출 응답: %+v", recovery)
		env.kratos.take()
	})
}

func TestEnvoyWithPolicyIdentifierLimitRefused(t *testing.T) {
	env := startPolicy(t)
	identifier := "refused-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"

	t.Run("policy 서비스가 거절한 제출은 세지 않아 거절한 뒤에도 같은 식별자의 제출을 넘긴다", func(t *testing.T) {
		for i := range identifierLimit + 3 {
			resp := loginAs(t, "/identity/self-service/login?flow=a&x=1", "203.0.113.120", identifier)
			require.Equal(t, 400, resp.status, "%d번째 응답: %+v", i+1, resp)
		}
		resp := loginAs(t, "/identity/self-service/login?flow=a", "203.0.113.120", identifier)
		require.Equal(t, 200, resp.status, "응답: %+v", resp)
		env.kratos.take()
	})
}
