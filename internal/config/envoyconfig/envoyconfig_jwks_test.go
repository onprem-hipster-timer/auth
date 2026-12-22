package envoyconfig_test

import (
	"maps"
	"testing"
	"time"

	jwtv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/jwt_authn/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// remoteJWKS는 s로 생성한 모든 리스너의 jwt_authn 필터에 있는 provider의 JWKS 설정이다.
func remoteJWKS(t *testing.T, s envoyconfig.Settings) []*jwtv3.RemoteJwks {
	t.Helper()
	var remotes []*jwtv3.RemoteJwks
	for _, m := range renderedManagers(t, s) {
		for _, f := range m.GetHttpFilters() {
			var c jwtv3.JwtAuthentication
			if !f.GetTypedConfig().MessageIs(&c) {
				continue
			}
			require.NoError(t, f.GetTypedConfig().UnmarshalTo(&c))
			for _, p := range c.GetProviders() {
				remotes = append(remotes, p.GetRemoteJwks())
			}
		}
	}
	return remotes
}

func TestAdminJWKSFetch(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합의 관리 경로 토큰 확인은 JWKS를 미리 받지 않고 토큰을 확인할 때 받아 10분 동안 보관한다", func(t *testing.T) {
			remotes := remoteJWKS(t, s)
			if s.AdminJWT == nil {
				require.Empty(t, remotes, "관리 경로 토큰을 끈 설정의 JWKS")
				return
			}
			require.Len(t, remotes, 1, "JWKS를 받는 provider 수")
			require.Nil(t, remotes[0].GetAsyncFetch(), "async_fetch")
			require.Equal(t, 10*time.Minute, remotes[0].GetCacheDuration().AsDuration(), "cache_duration")
		})
	}
}
