package kratosconfig_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
)

func TestRenderGolden(t *testing.T) {
	for name, h := range map[string]kratosconfig.Hooks{
		"no-hook-url":  {SchemaID: "guest"},
		"hook-url":     {URL: "http://app:8000/internal/kratos/hooks", Authorization: "Bearer hook-secret-1", SchemaID: "guest"},
		"no-schema-id": {},
	} {
		t.Run("Render 결과는 testdata/"+name+".json과 글자 하나까지 같다", func(t *testing.T) {
			want, err := os.ReadFile("testdata/" + name + ".json")
			require.NoError(t, err)
			got, err := kratosconfig.Render(h)
			require.NoError(t, err)
			require.Equal(t, string(want), string(got))
		})
	}
}
