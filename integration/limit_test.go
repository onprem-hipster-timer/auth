//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithPolicyRateLimit(t *testing.T) {
	env := startPolicy(t)

	t.Run("X-Client-Ip가 같은 POST는 X-Forwarded-For가 달라도 60번까지 Kratos에 닿고 61번째는 Envoy가 429로 답한다", func(t *testing.T) {
		from := http.Header{"X-Client-Ip": {"203.0.113.50"}}
		for i := range 60 {
			from.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(i))
			resp := send(t, "POST", "/identity/self-service/login/api", from, "")
			require.NoError(t, resp.err, "%d번째 응답: %+v", i+1, resp)
			require.Equal(t, 200, resp.status, "%d번째 응답: %+v", i+1, resp)
		}
		resp := send(t, "POST", "/identity/self-service/login/api", http.Header{"X-Client-Ip": {"203.0.113.50"}, "X-Forwarded-For": {"198.51.100.61"}}, "")
		got := env.kratos.take()
		t.Logf("61번째 응답: %d %v %s", resp.status, resp.header, resp.body)
		// 첫 제출에서 61번째까지 1초가 안 걸리면 남은 시간은 60초 남짓이라 60이나 61이다
		retry := resp.header.Get("Retry-After")
		want := `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":` + retry + `}`
		require.Equal(t, 429, resp.status, "61번째 응답 %v %s, Kratos가 받은 요청 %d개", resp.header, resp.body, len(got))
		require.Equal(t, want, resp.body, "61번째 응답")
		require.Equal(t, "application/json", resp.contentType, "61번째 응답")
		require.Len(t, got, 60, "Kratos가 받은 요청")
		require.Contains(t, []string{"60", "61"}, retry, "61번째 응답의 Retry-After")
		require.Equal(t, "60", resp.header.Get("X-RateLimit-Limit"), "61번째 응답 %v", resp.header)
		require.Equal(t, "0", resp.header.Get("X-RateLimit-Remaining"), "61번째 응답 %v", resp.header)
		require.Equal(t, retry, resp.header.Get("X-RateLimit-Reset"), "61번째 응답 %v", resp.header)
		other := send(t, "POST", "/identity/self-service/login/api", http.Header{"X-Client-Ip": {"203.0.113.51"}}, "")
		require.Equal(t, 200, other.status, "다른 IP의 응답: %+v", other)
		hydraResp := send(t, "POST", "/oauth2/token", from, "")
		require.Equal(t, 200, hydraResp.status, "Hydra로 가는 응답: %+v", hydraResp)
		require.Len(t, env.hydra.take(), 1, "Hydra가 받은 요청")
		env.kratos.take()
	})
}

func TestEnvoyWithPolicyRateLimitPeerAddress(t *testing.T) {
	env := startPolicy(t)

	t.Run("X-Client-Ip가 없거나 IP 하나가 아니면 X-Forwarded-For 등이 달라도 같은 연결 쪽 주소로 세어 61번째는 429로 답한다", func(t *testing.T) {
		for i := range 60 {
			from := http.Header{"X-Forwarded-For": {"198.51.100." + strconv.Itoa(i)}, "True-Client-Ip": {"198.51.101." + strconv.Itoa(i)}}
			if i%2 == 1 {
				from.Set("X-Client-Ip", "203.0.113."+strconv.Itoa(i)+", 203.0.114.1")
			}
			resp := send(t, "POST", "/identity/self-service/login/api", from, "")
			require.NoError(t, resp.err, "%d번째 응답: %+v", i+1, resp)
			require.Equal(t, 200, resp.status, "%d번째 응답: %+v", i+1, resp)
		}
		resp := send(t, "POST", "/identity/self-service/login/api", http.Header{"X-Forwarded-For": {"198.51.100.200"}}, "")
		got := env.kratos.take()
		require.Equal(t, 429, resp.status, "61번째 응답 %v %s, Kratos가 받은 요청 %d개", resp.header, resp.body, len(got))
		require.Len(t, got, 60, "Kratos가 받은 요청")
	})
}
