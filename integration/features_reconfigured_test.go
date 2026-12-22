//go:build integration

package integration

import (
	"bufio"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// featuresEnvValue는 features.env에 적힌 name의 값이다.
func featuresEnvValue(t *testing.T, name string) string {
	t.Helper()
	f, err := os.Open("features.env")
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	for s := bufio.NewScanner(f); s.Scan(); {
		if value, ok := strings.CutPrefix(s.Text(), name+"="); ok {
			return value
		}
	}
	require.Failf(t, "features.env에 값이 없음", "features.env에 %s가 없음", name)
	return ""
}

// compose.features.yaml의 test-features-ory-reconfigured가 ORIGIN_HEADER_VALUE를 features.env와 다른 값으로 바꿔
// docker compose run으로 실행한다. deploy/compose.yaml이 config를 다시 생성하고 envoy와 네임스페이스를 공유하는 컨테이너를
// 재시작한 상태에서 실행된다.
func TestEnvoyWithFeaturesReconfiguredOrigin(t *testing.T) {
	value, previous := envvar.OriginHeaderValue.Value(), featuresEnvValue(t, envvar.OriginHeaderValue.Name)
	require.NotEmpty(t, value, "%s를 features.env와 다른 값으로 설정해 실행해야 함", envvar.OriginHeaderValue.Name)
	require.NotEqual(t, previous, value, "%s를 features.env와 다른 값으로 설정해 실행해야 함", envvar.OriginHeaderValue.Name)
	startKratosPolicy(t)

	t.Run("바꾼 값의 헤더를 붙인 요청은 Kratos와 Hydra로 전달한다", func(t *testing.T) {
		kratos := send(t, "GET", "/identity/health/ready", http.Header{}, "")
		hydra := send(t, "GET", "/.well-known/jwks.json", http.Header{}, "")
		require.Equal(t, 200, kratos.status, "Kratos 응답 %+v", kratos)
		require.Equal(t, 200, hydra.status, "Hydra 응답 %+v", hydra)
	})

	t.Run("바꾸기 전 값의 헤더를 붙인 요청은 403으로 응답한다", func(t *testing.T) {
		header := http.Header{}
		header.Set(originHeader, previous)
		resp := sendRaw(t, "GET", "/identity/health/ready", header, "")
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
	})

	t.Run("/health/alive는 200으로 응답한다", func(t *testing.T) {
		resp := sendRaw(t, "GET", layout.AlivePath, http.Header{}, "")
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
	})
}
