//go:build integration

package integration

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// settingsFileValue는 compose.features.override.yaml이 운영자 설정 파일 자리에 넣는 file의 name 값이다.
func settingsFileValue(t *testing.T, file, name string) string {
	t.Helper()
	f, err := os.Open(file)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	for s := bufio.NewScanner(f); s.Scan(); {
		if value, ok := strings.CutPrefix(s.Text(), name+"="); ok {
			return value
		}
	}
	require.Failf(t, "설정 파일에 값이 없음", "%s에 %s가 없음", file, name)
	return ""
}

// settingsFileDuration은 settingsFileValue를 기간으로 읽은 값이다.
func settingsFileDuration(t *testing.T, name string) time.Duration {
	t.Helper()
	d, err := time.ParseDuration(settingsFileValue(t, "features.kratos.env", name))
	require.NoError(t, err, name)
	return d
}

func TestEnvoyWithFeaturesKratosSettingsFile(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, password)

	for kind, name := range map[string]string{
		"login":        "SELFSERVICE_FLOWS_LOGIN_LIFESPAN",
		"registration": "SELFSERVICE_FLOWS_REGISTRATION_LIFESPAN",
		"recovery":     "SELFSERVICE_FLOWS_RECOVERY_LIFESPAN",
	} {
		want := settingsFileDuration(t, name)
		t.Run(kind+" API 플로우의 유효 시간은 kratos.env의 "+name+"("+want.String()+")이다", func(t *testing.T) {
			resp := send(t, "GET", "/identity/self-service/"+kind+"/api", http.Header{"Accept": {"application/json"}}, "")
			require.Equal(t, want, lifespan(t, resp.body, "issued_at"), "유효 시간")
		})
	}

	want := settingsFileDuration(t, "SESSION_LIFESPAN")
	t.Run("로그인 세션의 유효 시간은 kratos.env의 SESSION_LIFESPAN("+want.String()+")이다", func(t *testing.T) {
		whoami := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {loginToken(t, email)}}, "")
		got := lifespan(t, whoami.body, "authenticated_at")
		require.Equal(t, want, got.Round(time.Second), "유효 시간 %s", got)
	})
}

func TestEnvoyWithFeaturesHydraSettingsFile(t *testing.T) {
	startKratosPolicy(t)
	claim := settingsFileValue(t, "features.hydra.env", "WEBFINGER_OIDC_DISCOVERY_SUPPORTED_CLAIMS")
	t.Run("discovery의 claims_supported에 hydra.env의 WEBFINGER_OIDC_DISCOVERY_SUPPORTED_CLAIMS가 있다", func(t *testing.T) {
		resp := send(t, "GET", "/.well-known/openid-configuration", http.Header{}, "")
		require.Equal(t, 200, resp.status, "응답: %s", resp.body)
		var discovery struct {
			Claims []string `json:"claims_supported"`
		}
		require.NoError(t, json.Unmarshal([]byte(resp.body), &discovery))
		require.Contains(t, discovery.Claims, claim)
	})
}
