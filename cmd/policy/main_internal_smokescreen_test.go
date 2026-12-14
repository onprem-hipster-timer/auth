package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

func TestWriteConfigSmokescreen(t *testing.T) {
	t.Run("smokescreen.json은 clientid.ProxyConfig가 만드는 Smokescreen 설정이다", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		require.NoError(t, writeConfig(dir, environmentPaths{}))
		got, err := os.ReadFile(dir + "/smokescreen.json")
		require.NoError(t, err)
		require.Equal(t, string(clientid.ProxyConfig()), string(got))
	})
}
