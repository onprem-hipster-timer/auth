//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// createIdentityStatus는 Kratos 관리 API로 schema의 identity를 traits로 만든 응답의 상태 코드다.
func createIdentityStatus(t *testing.T, schema string, traits map[string]any) int {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"schema_id": schema, "traits": traits})
	req, err := http.NewRequestWithContext(t.Context(), "POST", kratosAdmin+"/admin/identities", strings.NewReader(string(body)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestEnvoyWithKratosIdentitySchemaASCII(t *testing.T) {
	startKratosPolicy(t)

	for _, c := range []struct {
		name, schema string
		traits       map[string]any
		want         int
	}{
		{"ASCII 밖의 문자가 있는 게스트 handle은 400", "guest", map[string]any{"handle": "é" + uniqueHandle("ascii"), "name": "게스트"}, 400},
		{"ASCII 문자만 있는 게스트 handle은 201", "guest", map[string]any{"handle": uniqueHandle("ascii"), "name": "게스트"}, 201},
		{"ASCII 밖의 문자가 있는 회원 email은 400", "default", map[string]any{"email": "é" + memberEmail()}, 400},
		{"ASCII 문자만 있는 회원 email은 201", "default", map[string]any{"email": memberEmail()}, 201},
	} {
		t.Run("관리 API로 만드는 identity의 "+c.name+"로 답한다", func(t *testing.T) {
			require.Equal(t, c.want, createIdentityStatus(t, c.schema, c.traits))
		})
	}
}
