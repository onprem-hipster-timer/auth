package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// hookClientSecret은 dir의 client.json에 든 비밀 값이다.
func hookClientSecret(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(dir + "/client.json")
	require.NoError(t, err)
	var clients []struct {
		Secret string `json:"client_secret"`
	}
	require.NoError(t, json.Unmarshal(data, &clients))
	require.Len(t, clients, 1)
	return clients[0].Secret
}

func TestWriteConfigHookClient(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("KRATOS_HOOK_URL", "http://app:8000/hooks")
	t.Setenv("KRATOS_HOOK_AUDIENCE", "app-kratos-hook")
	dir := t.TempDir()
	out := environmentPaths{hookClient: t.TempDir()}
	require.NoError(t, writeConfig(dir, out))
	secret := hookClientSecret(t, out.hookClient)

	t.Run("KRATOS_HOOK_URL을 설정하면 훅 클라이언트 파일 client.json 하나만 0644로 쓴다", func(t *testing.T) {
		entries, err := os.ReadDir(out.hookClient)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Equal(t, "client.json", entries[0].Name())
		info, err := entries[0].Info()
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o644), info.Mode().Perm())
	})
	t.Run("envoy.json에 훅 리스너가 있고 비밀 값은 없으며, kratos.json의 web hook은 훅 리스너로 간다", func(t *testing.T) {
		envoy, err := os.ReadFile(dir + "/envoy.json")
		require.NoError(t, err)
		require.Contains(t, string(envoy), `"name": "kratos_hook"`)
		require.NotContains(t, string(envoy), secret)
		require.NotContains(t, string(envoy), "/hook-client")
		kratos, err := os.ReadFile(dir + "/kratos.json")
		require.NoError(t, err)
		require.Contains(t, string(kratos), `"url": "http://127.0.0.1:8082/login"`)
		require.NotContains(t, string(kratos), "app:8000")
	})
	t.Run("같은 값으로 다시 실행하면 비밀 값을 바꾸지 않는다", func(t *testing.T) {
		require.NoError(t, writeConfig(dir, out))
		require.Equal(t, secret, hookClientSecret(t, out.hookClient))
	})
	t.Run("KRATOS_HOOK_URL을 지우고 다시 실행하면 훅 클라이언트 파일을 비우고 훅 리스너를 두지 않는다", func(t *testing.T) {
		t.Setenv("KRATOS_HOOK_URL", "")
		t.Setenv("KRATOS_HOOK_AUDIENCE", "")
		require.NoError(t, writeConfig(dir, out))
		data, err := os.ReadFile(out.hookClient + "/client.json")
		require.NoError(t, err)
		require.Empty(t, data)
		envoy, err := os.ReadFile(dir + "/envoy.json")
		require.NoError(t, err)
		require.NotContains(t, string(envoy), "kratos_hook")
	})
	t.Run("KRATOS_HOOK_AUTHORIZATION에 값이 있으면 아무 파일도 쓰지 않고 그 이름을 적은 오류를 반환한다", func(t *testing.T) {
		t.Setenv("KRATOS_HOOK_AUTHORIZATION", "Bearer hook-secret-1")
		empty := environmentPaths{hookClient: t.TempDir()}
		configDir := t.TempDir()
		err := writeConfig(configDir, empty)
		require.Error(t, err)
		require.True(t, strings.HasPrefix(err.Error(), "KRATOS_HOOK_AUTHORIZATION"), err.Error())
		for _, d := range []string{configDir, empty.hookClient} {
			entries, _ := os.ReadDir(d)
			require.Empty(t, entries)
		}
	})
}
