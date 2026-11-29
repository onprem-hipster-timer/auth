//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// whoamiStatus는 token으로 Envoy를 거쳐 whoami를 요청한 응답 상태다.
func whoamiStatus(t *testing.T, token string) int {
	t.Helper()
	return send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {token}}, "").status
}

// lifespan은 JSON 본문의 두 시각 필드 from, to의 차이다.
func lifespan(t *testing.T, body, from, to string) time.Duration {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(body), &fields); err != nil {
		t.Fatalf("본문: %s", body)
	}
	start, err1 := time.Parse(time.RFC3339Nano, fields[from].(string))
	end, err2 := time.Parse(time.RFC3339Nano, fields[to].(string))
	if err1 != nil || err2 != nil {
		t.Fatalf("%s %v, %s %v", from, err1, to, err2)
	}
	return end.Sub(start)
}

func TestEnvoyWithKratosSessionRevocation(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	t.Run("복구 코드로 세션을 만들면 기존 로그인 세션은 whoami에 401로 응답한다", func(t *testing.T) {
		before := loginToken(t, email, password)
		recoverySession(t, email)
		if status := whoamiStatus(t, before); status != 401 {
			t.Fatalf("기존 세션의 whoami 응답 %d", status)
		}
	})

	t.Run("복구 세션으로 비밀번호를 변경하면 복구 후에 만든 다른 로그인 세션도 whoami에 401로 응답한다", func(t *testing.T) {
		recoveryToken, settingsFlow := recoverySession(t, email)
		other := loginToken(t, email, password)
		changed := submit(t, "/identity/self-service/settings?flow="+settingsFlow, http.Header{"X-Session-Token": {recoveryToken}},
			`{"method":"password","password":"`+newPassword+`"}`)
		if changed.status != 200 || !strings.Contains(changed.body, `"state":"success"`) {
			t.Fatalf("설정 응답: %d %s", changed.status, changed.body)
		}
		if status := whoamiStatus(t, other); status != 401 {
			t.Fatalf("다른 세션의 whoami 응답 %d", status)
		}
		if status := whoamiStatus(t, recoveryToken); status != 200 {
			t.Fatalf("복구 세션의 whoami 응답 %d", status)
		}
	})
}

func TestEnvoyWithKratosLifespans(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	for kind, want := range map[string]time.Duration{"login": 10 * time.Minute, "registration": 10 * time.Minute, "recovery": 15 * time.Minute} {
		t.Run(kind+" API 플로우의 유효 시간은 "+want.String()+"이다", func(t *testing.T) {
			resp := send(t, "GET", "/identity/self-service/"+kind+"/api", http.Header{"Accept": {"application/json"}}, "")
			if got := lifespan(t, resp.body, "issued_at", "expires_at"); got != want {
				t.Fatalf("유효 시간 %s", got)
			}
		})
	}

	t.Run("로그인 세션의 유효 시간은 720시간이다", func(t *testing.T) {
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {loginToken(t, email, password)}}, "")
		if got := lifespan(t, whoami.body, "authenticated_at", "expires_at"); got.Round(time.Second) != 720*time.Hour {
			t.Fatalf("유효 시간 %s", got)
		}
	})
}
