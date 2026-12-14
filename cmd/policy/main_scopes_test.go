package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteConfigScopes(t *testing.T) {
	for name, c := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"CLIENT_ID_METADATA_ENABLED를 끄면 discovery 문서에 더하는 scope가 없다": {nil, []string{}},
		"CLIENT_ID_METADATA_ENABLED를 켜면 discovery 문서에 읽기, 쓰기 scope를 더한다": {
			map[string]string{"CLIENT_ID_METADATA_ENABLED": "true", "SECOND_FACTOR_ENABLED": "true", "TURNSTILE_SECRET_KEY": "key"},
			[]string{"mcp:read", "mcp:write"}},
		"CLIENT_ID_METADATA_ENABLED를 켜고 scope를 정하면 discovery 문서에 그 scope를 더한다": {
			map[string]string{"CLIENT_ID_METADATA_ENABLED": "true", "SECOND_FACTOR_ENABLED": "true", "TURNSTILE_SECRET_KEY": "key",
				"CLIENT_ID_METADATA_READ_SCOPE":  "files:read",
				"CLIENT_ID_METADATA_WRITE_SCOPE": "files:write"}, []string{"files:read", "files:write"}},
		"CLIENT_ID_METADATA_ENABLED를 켜고 선택 scope를 정하면 discovery 문서에 읽기, 쓰기 scope 뒤에 선택 scope를 더한다": {
			map[string]string{"CLIENT_ID_METADATA_ENABLED": "true", "SECOND_FACTOR_ENABLED": "true", "TURNSTILE_SECRET_KEY": "key",
				"CLIENT_ID_METADATA_OPT_IN_SCOPES": "files:share,files:delete"},
			[]string{"mcp:read", "mcp:write", "files:share", "files:delete"}},
	} {
		t.Run(name, func(t *testing.T) {
			clearConfigEnv(t)
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			dir := t.TempDir()
			require.NoError(t, writeConfig(dir, environmentPaths{}))
			got, err := os.ReadFile(dir + "/hydra.json")
			require.NoError(t, err)
			var hydra struct {
				Webfinger struct {
					OIDCDiscovery struct {
						SupportedScope []string `json:"supported_scope"`
					} `json:"oidc_discovery"`
				} `json:"webfinger"`
			}
			require.NoError(t, json.Unmarshal(got, &hydra))
			require.Equal(t, c.want, hydra.Webfinger.OIDCDiscovery.SupportedScope)
		})
	}
	t.Run("쓸 수 없는 scope를 정하면 설정 파일을 쓰지 않는다", func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv("CLIENT_ID_METADATA_WRITE_SCOPE", "openid")
		dir := t.TempDir()
		require.Error(t, writeConfig(dir, environmentPaths{}))
		entries, _ := os.ReadDir(dir)
		require.Empty(t, entries)
	})
}
