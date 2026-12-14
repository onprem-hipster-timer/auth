package envoyconfig_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

func TestFromEnvClientIDMetadata(t *testing.T) {
	t.Run("CLIENT_ID_METADATA_ENABLED를 설정하지 않으면 토큰 엔드포인트를 policy 서비스로 보내지 않는다", func(t *testing.T) {
		setEnv(t, nil)
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.False(t, s.ClientIDMetadata)
	})
	t.Run("CLIENT_ID_METADATA_ENABLED=true면 토큰 엔드포인트도 policy 서비스를 거친다", func(t *testing.T) {
		setEnv(t, map[string]string{"CLIENT_ID_METADATA_ENABLED": "true"})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.True(t, s.ClientIDMetadata)
	})
	t.Run("CLIENT_ID_METADATA_ENABLED를 읽을 수 없으면 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
		setEnv(t, map[string]string{"CLIENT_ID_METADATA_ENABLED": "on"})
		_, err := envoyconfig.FromEnv()
		require.ErrorContains(t, err, "CLIENT_ID_METADATA_ENABLED")
	})
}
