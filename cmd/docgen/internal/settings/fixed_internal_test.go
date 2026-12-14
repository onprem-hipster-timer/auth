package settings

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/operatorenv"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

func TestFixedSettings(t *testing.T) {
	got, err := FixedSettings()
	require.NoError(t, err)
	kratos, err := kratosconfig.Render(kratosconfig.Hooks{SchemaID: "guest"})
	require.NoError(t, err)
	hydra, err := hydraconfig.Render(consent.ClaimNames, []string{"mcp:read", "mcp:write"})
	require.NoError(t, err)
	for marker, s := range map[string]struct {
		config  []byte
		managed []string
	}{"kratos": {kratos, kratosconfig.ComposeEnvironment}, "hydra": {hydra, hydraconfig.ComposeEnvironment}} {
		start, end := "<!-- fixed-settings:"+marker+":start -->\n", "<!-- fixed-settings:"+marker+":end -->\n"
		_, rest, ok := strings.Cut(got, start)
		require.True(t, ok, "%s 시작 표시가 없음", marker)
		section, _, ok := strings.Cut(rest, end)
		require.True(t, ok, "%s 끝 표시가 없음", marker)
		keys, err := operatorenv.Keys(s.config)
		require.NoError(t, err)
		t.Run(marker+" 표는 운영자 설정 파일 검사가 쓰는 설정 키를 모두 한 줄씩 적는다", func(t *testing.T) {
			for _, key := range keys {
				require.Contains(t, section, "| `"+key+"` | ")
			}
			require.Equal(t, len(keys)+2, strings.Count(section, "\n|"), "표의 줄 수")
		})
		t.Run(marker+" 표 뒤에 auth가 정하는 변수를 모두 적는다", func(t *testing.T) {
			for _, name := range s.managed {
				require.Contains(t, section, "`"+name+"`")
			}
		})
	}
}
