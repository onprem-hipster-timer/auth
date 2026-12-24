package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/smokescreen"
)

func TestWriteConfigSmokescreen(t *testing.T) {
	t.Run("smokescreen.json은 smokescreen.Config가 만드는 Smokescreen 설정이다", func(t *testing.T) {
		clearConfigEnv(t)
		dir := t.TempDir()
		require.NoError(t, writeConfig(dir, environmentPaths{}))
		got, err := os.ReadFile(dir + "/smokescreen.json")
		require.NoError(t, err)
		require.Equal(t, string(smokescreen.Config()), string(got))
	})
	t.Run("CLIENT_ID_METADATA_RESOLVER를 설정하면 smokescreen.json에 resolver_addresses가 있다", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv("CLIENT_ID_METADATA_RESOLVER", "https://dns.example.net/dns-query")
		dir := t.TempDir()
		require.NoError(t, writeConfig(dir, environmentPaths{}))
		got, err := os.ReadFile(dir + "/smokescreen.json")
		require.NoError(t, err)
		require.Contains(t, string(got), `"resolver_addresses"`)
	})
}
