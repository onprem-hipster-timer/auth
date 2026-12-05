package kratosconfig_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// schemaCredentials는 deploy/kratos의 identity schema 파일 file에서 traits의 각 값이 Kratos 자격 증명에 쓰이는 설정이다.
func schemaCredentials(t *testing.T, file string) map[string]map[string]any {
	t.Helper()
	data, err := os.ReadFile("../../../deploy/kratos/" + file)
	require.NoError(t, err)
	var schema struct {
		Properties struct {
			Traits struct {
				Properties map[string]struct {
					Kratos struct {
						Credentials map[string]any `json:"credentials"`
					} `json:"ory.sh/kratos"`
				} `json:"properties"`
			} `json:"traits"`
		} `json:"properties"`
	}
	require.NoError(t, json.Unmarshal(data, &schema))
	out := map[string]map[string]any{}
	for name, p := range schema.Properties.Traits.Properties {
		out[name] = p.Kratos.Credentials
	}
	return out
}

func TestIdentitySchemaSecondFactor(t *testing.T) {
	t.Run("회원 schema의 email은 TOTP 계정 이름이다", func(t *testing.T) {
		require.Equal(t, map[string]any{"account_name": true}, schemaCredentials(t, "identity.schema.json")["email"]["totp"])
	})
	t.Run("게스트 schema에는 TOTP 설정이 없다", func(t *testing.T) {
		data, err := os.ReadFile("../../../deploy/kratos/guest.schema.json")
		require.NoError(t, err)
		require.NotContains(t, string(data), "totp")
		for name, credentials := range schemaCredentials(t, "guest.schema.json") {
			require.NotContains(t, credentials, "totp", name)
		}
	})
}
