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

// sendChunked는 길이를 모르는 본문으로 Transfer-Encoding: chunked 제출을 header와 함께 path로 보낸다. send와 같이 header에
// X-Forwarded-For 키가 없으면 testAddress로 붙인다.
func sendChunked(t *testing.T, path, payload string, header http.Header) reply {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "POST", envoyURL+path, io.MultiReader(strings.NewReader(payload)))
	require.NoError(t, err)
	req.Header = withTestAddress(t, header)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	return reply{status: resp.StatusCode, body: string(data)}
}

// assertDelivered는 payload를 chunked로 path에 보내면 200으로 응답하고 to가 같은 바이트의 요청 하나를 받는지 검사한다.
func assertDelivered(t *testing.T, path, payload string, to *upstream) {
	t.Helper()
	resp := sendChunked(t, path, payload, nil)
	got := to.take()
	require.Equal(t, 200, resp.status, "받은 요청 %d개", len(got))
	require.Len(t, got, 1, "받은 요청")
	require.Equal(t, payload, got[0].body)
}

func TestEnvoyWithPolicyBodySize(t *testing.T) {
	env := startPolicy(t)

	t.Run("300KB chunked 로그인 제출은 바이트 그대로 Kratos에 닿는다", func(t *testing.T) {
		assertDelivered(t, "/identity/self-service/login?flow=a", passwordBody(300_000), env.kratos)
	})

	t.Run("2MB chunked 로그인 제출은 Kratos에 닿지 않고 Envoy가 413으로 답한다", func(t *testing.T) {
		resp := sendChunked(t, "/identity/self-service/login?flow=a", passwordBody(2_000_000), nil)
		got := env.kratos.take()
		t.Logf("응답 %d %s", resp.status, resp.body)
		require.Equal(t, 413, resp.status, "Kratos가 받은 요청 %d개", len(got))
		require.Empty(t, got, "Kratos가 받은 요청")
	})

	// policy 서비스가 요청 헤더에 늦게 답하는 동안 본문이 버퍼 한도(1 MiB)를 넘게 와도 Envoy는 413으로 끝내고,
	// 한도까지의 본문은 Kratos에 그대로 넘긴다
	late := http.Header{"X-Test-Policy-Delay": {"300ms"}}
	exact := passwordBody((1 << 20) - len(passwordBody(0)))
	for _, c := range []struct {
		name, payload string
		status        int
	}{
		{"2MB", passwordBody(2_000_000), 413},
		{"1 MiB를 1바이트 넘는", exact + " ", 413},
		{"딱 1 MiB인", exact, 200},
	} {
		t.Run("policy 서비스가 요청 헤더에 300ms 늦게 답할 때 "+c.name+" chunked 로그인 제출은 "+strconv.Itoa(c.status)+"으로 끝난다", func(t *testing.T) {
			for i := range 3 {
				resp := sendChunked(t, "/identity/self-service/login?flow=a", c.payload, late.Clone())
				got := env.kratos.take()
				reached := len(got) == 1 && got[0].body == c.payload
				require.Equal(t, c.status, resp.status, "%d번째 응답, Kratos가 받은 요청 %d개", i+1, len(got))
				require.Equal(t, c.status == 200, reached, "%d번째 응답이 Kratos에 닿음, Kratos가 받은 요청 %d개", i+1, len(got))
			}
		})
	}

	t.Run("Hydra로 가는 900KB chunked 제출은 바이트 그대로 Hydra에 닿는다", func(t *testing.T) {
		assertDelivered(t, "/oauth2/token", passwordBody(900_000), env.hydra)
	})

	for path, to := range map[string]*upstream{"/oauth2/token": env.hydra, "/consent": env.consent} {
		t.Run(path+" 경로로 가는 2MB chunked 제출은 전달되지 않고 Envoy가 413으로 답한다", func(t *testing.T) {
			resp := sendChunked(t, path, passwordBody(2_000_000), nil)
			got := to.take()
			require.Equal(t, 413, resp.status, "받은 요청 %d개", len(got))
			require.Empty(t, got, "받은 요청")
		})
	}
}

func TestEnvoyWithPolicySubmitRules(t *testing.T) {
	env := startPolicy(t)

	t.Run("최상위 키에 점이 있는 JSON 가입 제출은 Kratos에 닿지 않고 400 invalid_request_body로 거절된다", func(t *testing.T) {
		resp := do(t, "POST", "/identity/self-service/registration?flow=a", "application/json", `{"method":"password","traits.email":"a@example.com"}`)
		got := env.kratos.take()
		want := `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`
		require.Equal(t, 400, resp.status, "응답 %+v, Kratos가 받은 요청: %+v", resp, got)
		require.Equal(t, want, resp.body)
		require.Empty(t, got, "Kratos가 받은 요청")
	})

	t.Run("쿼리 문자열에 flow 밖의 키가 있는 로그인 제출은 Kratos에 닿지 않고 400으로 거절된다", func(t *testing.T) {
		resp := do(t, "POST", "/identity/self-service/login?flow=a&identifier=b", "application/json", `{"method":"password"}`)
		t.Logf("응답: %d %s %s", resp.status, resp.contentType, resp.body)
		want := `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`
		require.Equal(t, 400, resp.status, "응답 %+v", resp)
		require.Equal(t, "application/json", resp.contentType)
		require.Equal(t, want, resp.body)
		require.Empty(t, env.kratos.take(), "Kratos가 받은 요청")
	})

	t.Run("JSON 소셜 가입 제출은 traits.email을 뺀 본문과 그 길이의 Content-Length로 Kratos에 닿고 courier를 한 번 부른다", func(t *testing.T) {
		resp := do(t, "POST", "/identity/self-service/registration?flow=a", "application/json",
			`{"method":"oidc","provider":"example","traits":{"email":"a@example.com","name":"홍길동"}}`)
		got := env.kratos.take()
		t.Logf("응답: %d, Kratos가 받은 요청: %+v", resp.status, got)
		want := `{"method":"oidc","provider":"example","traits":{"name":"홍길동"}}`
		require.Equal(t, 200, resp.status, "Kratos가 받은 요청: %+v", got)
		require.Len(t, got, 1, "Kratos가 받은 요청")
		require.Equal(t, want, got[0].body, "Kratos가 받은 요청: %+v", got)
		require.Equal(t, strconv.Itoa(len(want)), got[0].contentLength, "Kratos가 받은 요청: %+v", got)
		require.Empty(t, got[0].transferEncoding, "Kratos가 받은 요청: %+v", got)
		require.Equal(t, 1, env.mail.count(), "courier 호출 수")
	})

	t.Run("폼 소셜 로그인 제출은 traits.email을 뺀 본문과 그 길이의 Content-Length로 Kratos에 닿는다", func(t *testing.T) {
		do(t, "POST", "/identity/self-service/login?flow=a", "application/x-www-form-urlencoded", "method=oidc&provider=example&traits.email=a%40example.com")
		got := env.kratos.take()
		t.Logf("Kratos가 받은 요청: %+v", got)
		want := "method=oidc&provider=example"
		require.Len(t, got, 1, "Kratos가 받은 요청")
		require.Equal(t, want, got[0].body, "Kratos가 받은 요청: %+v", got)
		require.Equal(t, strconv.Itoa(len(want)), got[0].contentLength, "Kratos가 받은 요청: %+v", got)
	})

	t.Run("깨진 JSON 소셜 로그인 제출은 Kratos에 닿지 않고 400으로 거절된다", func(t *testing.T) {
		resp := do(t, "POST", "/identity/self-service/login?flow=a", "application/json", `{"method":`)
		got := env.kratos.take()
		require.Equal(t, 400, resp.status, "Kratos가 받은 요청: %+v", got)
		require.Empty(t, got, "Kratos가 받은 요청")
	})
}
