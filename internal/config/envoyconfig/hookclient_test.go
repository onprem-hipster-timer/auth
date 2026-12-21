package envoyconfig_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// hookClientJSON은 HookClientFile이 쓰는 Hydra 클라이언트 목록의 한 항목이다.
type hookClientJSON struct {
	ID                      string   `json:"client_id"`
	Secret                  string   `json:"client_secret"`
	GrantTypes              []string `json:"grant_types"`
	Audience                []string `json:"audience"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// parseHookClient는 HookClientFile의 내용에 담긴 클라이언트 하나다.
func parseHookClient(t *testing.T, data []byte) hookClientJSON {
	t.Helper()
	var clients []hookClientJSON
	require.NoError(t, json.Unmarshal(data, &clients))
	require.Len(t, clients, 1)
	return clients[0]
}

func TestHookClientFile(t *testing.T) {
	hook := &envoyconfig.KratosHook{URL: "http://app/hooks", Audience: "app-kratos-hook", ClientID: "kratos-hook"}
	file, err := envoyconfig.HookClientFile(hook, nil)
	require.NoError(t, err)
	client := parseHookClient(t, file)

	t.Run("Hydra 클라이언트는 client_credentials만 받고 client_secret_post로 인증하며 KRATOS_HOOK_AUDIENCE만 요청할 수 있다", func(t *testing.T) {
		require.Equal(t, "kratos-hook", client.ID)
		require.Equal(t, []string{"client_credentials"}, client.GrantTypes)
		require.Equal(t, "client_secret_post", client.TokenEndpointAuthMethod)
		require.Equal(t, []string{"app-kratos-hook"}, client.Audience)
		require.Len(t, client.Secret, 43)
	})
	t.Run("기존 클라이언트 파일이 있으면 그 비밀 값을 그대로 쓴다", func(t *testing.T) {
		again, err := envoyconfig.HookClientFile(&envoyconfig.KratosHook{Audience: "other", ClientID: "other-id"}, file)
		require.NoError(t, err)
		other := parseHookClient(t, again)
		require.Equal(t, client.Secret, other.Secret)
		require.Equal(t, "other-id", other.ID)
	})
	for name, previous := range map[string][]byte{
		"기존 파일이 비어 있으면": {}, "기존 파일이 목록이 아니면": []byte(`{"client_secret":"x"}`),
		"기존 파일에 비밀 값이 없으면": []byte(`[{"client_id":"kratos-hook"}]`),
	} {
		t.Run(name+" 비밀 값을 새로 만든다", func(t *testing.T) {
			again, err := envoyconfig.HookClientFile(hook, previous)
			require.NoError(t, err)
			secret := parseHookClient(t, again).Secret
			require.Len(t, secret, 43)
			require.NotEqual(t, client.Secret, secret)
		})
	}
	t.Run("훅이 없으면 빈 내용이다", func(t *testing.T) {
		empty, err := envoyconfig.HookClientFile(nil, file)
		require.NoError(t, err)
		require.Empty(t, empty)
	})
}
