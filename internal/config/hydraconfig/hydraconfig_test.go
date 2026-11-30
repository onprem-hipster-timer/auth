package hydraconfig_test

import (
	"encoding/json"
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"

	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
)

func TestRender(t *testing.T) {
	out, err := hydraconfig.Render()
	require.NoError(t, err)
	var config struct {
		Serve map[string]struct {
			Host string `json:"host"`
			Port int    `json:"port"`
		} `json:"serve"`
		Strategies struct {
			AccessToken string `json:"access_token"`
		} `json:"strategies"`
		OAuth2 struct {
			AllowedTopLevelClaims []string `json:"allowed_top_level_claims"`
			RefreshTokenHook      string   `json:"refresh_token_hook"`
		} `json:"oauth2"`
	}
	require.NoError(t, json.Unmarshal(out, &config))
	t.Run("공개 API는 layout.HydraHost:HydraPort, 관리 API는 layout.HydraAdminHost:HydraAdminPort에서 받는다", func(t *testing.T) {
		require.Equal(t, layout.HydraHost, config.Serve["public"].Host)
		require.Equal(t, layout.HydraPort, config.Serve["public"].Port)
		require.Equal(t, layout.HydraAdminHost, config.Serve["admin"].Host)
		require.Equal(t, layout.HydraAdminPort, config.Serve["admin"].Port)
	})
	t.Run("액세스 토큰은 JWT다", func(t *testing.T) {
		require.Equal(t, "jwt", config.Strategies.AccessToken)
	})
	t.Run("액세스 토큰의 최상위 클레임은 consent.ClaimNames를 같은 순서로 허용한다", func(t *testing.T) {
		require.Equal(t, consent.ClaimNames, config.OAuth2.AllowedTopLevelClaims)
	})
	t.Run("리프레시 토큰 훅은 승인 서비스의 RefreshHookPath다", func(t *testing.T) {
		want := "http://" + net.JoinHostPort(layout.ConsentHost, strconv.Itoa(layout.ConsentPort)) + layout.RefreshHookPath
		require.Equal(t, want, config.OAuth2.RefreshTokenHook)
	})
}
