//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// whoamiStatus는 token으로 Envoy를 거쳐 whoami를 요청한 응답 상태다.
func whoamiStatus(t *testing.T, token string) int {
	t.Helper()
	return send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "").status
}

// lifespan은 JSON 본문의 시각 필드 from부터 expires_at까지의 시간이다.
func lifespan(t *testing.T, body, from string) time.Duration {
	t.Helper()
	const to = "expires_at"
	var fields map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &fields), "본문: %s", body)
	start, err1 := time.Parse(time.RFC3339Nano, fields[from].(string))
	end, err2 := time.Parse(time.RFC3339Nano, fields[to].(string))
	require.NoError(t, err1, "%s, %s %v", from, to, err2)
	require.NoError(t, err2, to)
	return end.Sub(start)
}

func TestEnvoyWithKratosSessionRevocation(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	t.Run("복구 코드로 세션을 만들면 기존 로그인 세션은 whoami에 401로 응답한다", func(t *testing.T) {
		before := loginToken(t, email)
		recoverySession(t, email)
		require.Equal(t, 401, whoamiStatus(t, before), "기존 세션의 whoami 응답")
	})

	t.Run("복구 세션으로 비밀번호를 변경하면 복구 후에 만든 다른 로그인 세션도 whoami에 401로 응답한다", func(t *testing.T) {
		recoveryToken, settingsFlow := recoverySession(t, email)
		other := loginToken(t, email)
		changed := submit(t, "/identity/self-service/settings?flow="+settingsFlow, http.Header{"X-Session-Token": {recoveryToken}},
			`{"method":"password","password":"`+newPassword+`"}`)
		require.Equal(t, 200, changed.status, "설정 응답: %s", changed.body)
		require.Contains(t, changed.body, `"state":"success"`)
		require.Equal(t, 401, whoamiStatus(t, other), "다른 세션의 whoami 응답")
		require.Equal(t, 200, whoamiStatus(t, recoveryToken), "복구 세션의 whoami 응답")
	})
}

func TestEnvoyWithKratosLifespans(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	for kind, want := range map[string]time.Duration{"login": 10 * time.Minute, "registration": 10 * time.Minute, "recovery": 15 * time.Minute} {
		t.Run(kind+" API 플로우의 유효 시간은 "+want.String()+"이다", func(t *testing.T) {
			resp := send(t, "GET", "/identity/self-service/"+kind+"/api", http.Header{"Accept": {"application/json"}}, "")
			require.Equal(t, want, lifespan(t, resp.body, "issued_at"), "유효 시간")
		})
	}

	t.Run("로그인 세션의 유효 시간은 720시간이다", func(t *testing.T) {
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {loginToken(t, email)}}, "")
		got := lifespan(t, whoami.body, "authenticated_at")
		require.Equal(t, 720*time.Hour, got.Round(time.Second), "유효 시간 %s", got)
	})
}
