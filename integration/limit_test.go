//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// addressLimit은 test.env가 정하지 않아 쓰는 RATE_LIMIT_PER_IP의 기본값이다.
const addressLimit = 60

// untilLimited는 header로 POST path 요청을 429가 올 때까지(최대 addressLimit+10번) 보내고, 429 전에 넘긴 요청 수와 429 응답을 돌려준다.
// Envoy는 주소마다 초당 addressLimit/60개씩 다시 채우므로, 보내는 동안 지난 시간만큼 addressLimit보다 몇 번 더 넘길 수 있다.
func untilLimited(t *testing.T, path string, header func(i int) http.Header) (int, reply) {
	t.Helper()
	for i := range addressLimit + 10 {
		resp := send(t, "POST", path, header(i), "")
		require.NoError(t, resp.err, "%d번째 응답: %+v", i+1, resp)
		if resp.status == 429 {
			return i, resp
		}
	}
	require.Fail(t, "429로 답하지 않음")
	return 0, reply{}
}

// requireRateLimited는 resp가 Envoy의 요청 제한 응답인지 검사한다.
func requireRateLimited(t *testing.T, resp reply) {
	t.Helper()
	retry := resp.header.Get("Retry-After")
	seconds, err := strconv.Atoi(retry)
	require.NoError(t, err, "Retry-After %q", retry)
	require.GreaterOrEqual(t, seconds, 1, "Retry-After")
	require.LessOrEqual(t, seconds, 60, "Retry-After")
	require.Equal(t, `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":`+retry+`}`, resp.body)
	require.Equal(t, "application/json", resp.contentType)
	require.Empty(t, resp.header.Values("X-RateLimit-Limit"), "응답 %v", resp.header)
}

func TestEnvoyWithPolicyRateLimit(t *testing.T) {
	env := startPolicy(t)

	t.Run("X-Forwarded-For의 맨 오른쪽 항목이 같은 POST는 왼쪽 항목이 달라도 60번 남짓 Kratos에 닿은 뒤 Envoy가 429로 답하고 policy 서비스에 묻지 않으며, 그 주소가 왼쪽 항목이면 세지 않는다", func(t *testing.T) {
		passed, resp := untilLimited(t, "/identity/self-service/login/api", func(i int) http.Header {
			return http.Header{"X-Forwarded-For": {"198.51.100." + strconv.Itoa(i) + ", 203.0.113.50"}}
		})
		got := env.kratos.take()
		require.GreaterOrEqual(t, passed, addressLimit, "429 전에 넘긴 요청")
		require.LessOrEqual(t, passed, addressLimit+5, "429 전에 넘긴 요청")
		require.Len(t, got, passed, "Kratos가 받은 요청")
		requireRateLimited(t, resp)
		streams := env.processStreams.Load()
		again := send(t, "POST", "/identity/self-service/registration/api", http.Header{"X-Forwarded-For": {"203.0.113.50"}}, "")
		require.Equal(t, 429, again.status, "같은 주소의 다른 경로 응답: %+v", again)
		require.Equal(t, streams, env.processStreams.Load(), "429로 답한 요청의 policy 서비스 스트림")
		require.Empty(t, env.kratos.take(), "Kratos가 받은 요청")
		left := send(t, "POST", "/identity/self-service/login/api", http.Header{"X-Forwarded-For": {"203.0.113.50, 203.0.113.52"}}, "")
		require.Equal(t, 200, left.status, "같은 주소를 왼쪽 항목에 둔 응답: %+v", left)
		env.kratos.take()
	})
	t.Run("다른 주소는 따로 세고 같은 주소의 다른 메서드는 함께 세며, Hydra로 가는 요청과 세션 조회는 세지 않는다", func(t *testing.T) {
		from := http.Header{"X-Forwarded-For": {"203.0.113.50"}}
		other := send(t, "POST", "/identity/self-service/login/api", http.Header{"X-Forwarded-For": {"203.0.113.51"}}, "")
		require.Equal(t, 200, other.status, "다른 주소의 응답: %+v", other)
		put := send(t, "PUT", "/identity/self-service/login/api", from, "")
		require.Equal(t, 429, put.status, "PUT 응답: %+v", put)
		for range addressLimit + 5 {
			require.Equal(t, 200, send(t, "POST", "/oauth2/token", from, "").status, "Hydra로 가는 응답")
			require.Equal(t, 200, send(t, "GET", "/identity/sessions/whoami", from, "").status, "세션 조회 응답")
		}
		env.kratos.take()
		env.hydra.take()
	})
}

func TestEnvoyWithPolicyRateLimitSettings(t *testing.T) {
	env := startPolicy(t)

	t.Run("설정 변경 제출도 같은 주소의 POST로 세어 Envoy가 policy 서비스에 묻기 전에 429로 답한다", func(t *testing.T) {
		passed, resp := untilLimited(t, "/identity/self-service/settings?flow=a", func(int) http.Header {
			return http.Header{"X-Forwarded-For": {"203.0.113.60"}}
		})
		require.GreaterOrEqual(t, passed, addressLimit, "429 전에 넘긴 요청")
		requireRateLimited(t, resp)
		login := send(t, "POST", "/identity/self-service/login/api", http.Header{"X-Forwarded-For": {"203.0.113.60"}}, "")
		require.Equal(t, 429, login.status, "같은 주소의 로그인 제출 응답: %+v", login)
		env.kratos.take()
	})
}

func TestEnvoyWithPolicyRateLimitPeerAddress(t *testing.T) {
	env := startPolicy(t)

	t.Run("X-Forwarded-For가 없거나 맨 오른쪽 항목이 IP 하나가 아니면 True-Client-Ip 등이 달라도 같은 연결 쪽 주소로 센다", func(t *testing.T) {
		passed, resp := untilLimited(t, "/identity/self-service/login/api", func(i int) http.Header {
			from := http.Header{"True-Client-Ip": {"198.51.101." + strconv.Itoa(i)}, "X-Forwarded-For": nil}
			switch i % 3 {
			case 1:
				from.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(i)+", unknown")
			case 2:
				from.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(i)+":443")
			}
			return from
		})
		require.GreaterOrEqual(t, passed, addressLimit, "429 전에 넘긴 요청")
		require.LessOrEqual(t, passed, addressLimit+5, "429 전에 넘긴 요청")
		requireRateLimited(t, resp)
		env.kratos.take()
	})
}
