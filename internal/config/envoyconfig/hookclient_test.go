package envoyconfig_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// hookClientJSON은 HookClientFiles가 쓰는 Hydra 클라이언트 목록의 한 항목이다.
type hookClientJSON struct {
	ID                      string   `json:"client_id"`
	Secret                  string   `json:"client_secret"`
	GrantTypes              []string `json:"grant_types"`
	Audience                []string `json:"audience"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// sdsSecret은 SDS 파일의 비밀 값 리소스 이름과 값이다.
func sdsSecret(t *testing.T, data []byte) (name, secret string) {
	t.Helper()
	var sds struct {
		Resources []struct {
			Type          string `json:"@type"`
			Name          string `json:"name"`
			GenericSecret struct {
				Secret struct {
					InlineString string `json:"inlineString"`
				} `json:"secret"`
			} `json:"genericSecret"`
		} `json:"resources"`
	}
	require.NoError(t, json.Unmarshal(data, &sds))
	require.Len(t, sds.Resources, 1)
	require.Equal(t, "type.googleapis.com/envoy.extensions.transport_sockets.tls.v3.Secret", sds.Resources[0].Type)
	return sds.Resources[0].Name, sds.Resources[0].GenericSecret.Secret.InlineString
}

func TestHookClientFiles(t *testing.T) {
	hook := &envoyconfig.KratosHook{URL: "http://app/hooks", Audience: "app-kratos-hook", ClientID: "kratos-hook"}
	files, err := envoyconfig.HookClientFiles(hook, nil)
	require.NoError(t, err)
	var clients []hookClientJSON
	require.NoError(t, json.Unmarshal(files["client.json"], &clients))
	require.Len(t, clients, 1)
	client := clients[0]

	t.Run("Hydra 클라이언트는 client_credentials만 받고 client_secret_post로 인증하며 KRATOS_HOOK_AUDIENCE만 요청할 수 있다", func(t *testing.T) {
		require.Equal(t, "kratos-hook", client.ID)
		require.Equal(t, []string{"client_credentials"}, client.GrantTypes)
		require.Equal(t, "client_secret_post", client.TokenEndpointAuthMethod)
		require.Equal(t, []string{"app-kratos-hook"}, client.Audience)
		require.Len(t, client.Secret, 43)
	})
	t.Run("Envoy가 읽는 SDS 파일과 Hydra 클라이언트의 비밀 값이 같고, id 파일은 클라이언트 id만 담는다", func(t *testing.T) {
		name, secret := sdsSecret(t, files["client-secret.json"])
		require.Equal(t, "kratos_hook_client_secret", name)
		require.Equal(t, client.Secret, secret)
		require.Equal(t, "kratos-hook", string(files["client-id"]))
	})
	t.Run("기존 클라이언트 파일이 있으면 그 비밀 값을 그대로 쓴다", func(t *testing.T) {
		again, err := envoyconfig.HookClientFiles(&envoyconfig.KratosHook{Audience: "other", ClientID: "other-id"}, files["client.json"])
		require.NoError(t, err)
		_, secret := sdsSecret(t, again["client-secret.json"])
		require.Equal(t, client.Secret, secret)
		require.Contains(t, string(again["client.json"]), `"other-id"`)
	})
	for name, previous := range map[string][]byte{
		"기존 파일이 비어 있으면": {}, "기존 파일이 목록이 아니면": []byte(`{"client_secret":"x"}`),
		"기존 파일에 비밀 값이 없으면": []byte(`[{"client_id":"kratos-hook"}]`),
	} {
		t.Run(name+" 비밀 값을 새로 만든다", func(t *testing.T) {
			again, err := envoyconfig.HookClientFiles(hook, previous)
			require.NoError(t, err)
			_, secret := sdsSecret(t, again["client-secret.json"])
			require.Len(t, secret, 43)
			require.NotEqual(t, client.Secret, secret)
		})
	}
	t.Run("훅이 없으면 세 파일 모두 빈 내용이다", func(t *testing.T) {
		empty, err := envoyconfig.HookClientFiles(nil, files["client.json"])
		require.NoError(t, err)
		require.Len(t, empty, 3)
		for name, data := range empty {
			require.Empty(t, data, name)
		}
	})
}
