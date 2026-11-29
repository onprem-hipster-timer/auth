//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"
)

func TestEnvoyWithPolicyRateLimit(t *testing.T) {
	env := startPolicy(t)

	t.Run("X-Client-Ip 마지막 값이 같은 POST는 X-Forwarded-For가 달라도 60번까지 Kratos에 닿고 61번째는 Envoy가 429로 답한다", func(t *testing.T) {
		from := http.Header{"X-Client-Ip": {"10.0.0.1, 203.0.113.50"}}
		for i := range 60 {
			from.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(i))
			if resp := send(t, "POST", "/identity/self-service/login/api", from, ""); resp.err != nil || resp.status != 200 {
				t.Fatalf("%d번째 응답: %+v", i+1, resp)
			}
		}
		resp := send(t, "POST", "/identity/self-service/login/api", http.Header{"X-Client-Ip": {"203.0.113.50"}, "X-Forwarded-For": {"198.51.100.61"}}, "")
		got := env.kratos.take()
		t.Logf("61번째 응답: %d %v %s", resp.status, resp.header, resp.body)
		// 첫 제출에서 61번째까지 1초가 안 걸리면 남은 시간은 60초 남짓이라 60이나 61이다
		retry := resp.header.Get("Retry-After")
		want := `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":` + retry + `}`
		if resp.status != 429 || resp.body != want || resp.contentType != "application/json" || len(got) != 60 ||
			(retry != "60" && retry != "61") || resp.header.Get("X-RateLimit-Limit") != "60" ||
			resp.header.Get("X-RateLimit-Remaining") != "0" || resp.header.Get("X-RateLimit-Reset") != retry {
			t.Fatalf("61번째 응답 %d %v %s, Kratos가 받은 요청 %d개", resp.status, resp.header, resp.body, len(got))
		}
		if other := send(t, "POST", "/identity/self-service/login/api", http.Header{"X-Client-Ip": {"203.0.113.51"}}, ""); other.status != 200 {
			t.Fatalf("다른 IP의 응답: %+v", other)
		}
		if hydraResp := send(t, "POST", "/oauth2/token", from, ""); hydraResp.status != 200 || len(env.hydra.take()) != 1 {
			t.Fatalf("Hydra로 가는 응답: %+v", hydraResp)
		}
		env.kratos.take()
	})
}
