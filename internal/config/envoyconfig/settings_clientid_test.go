package envoyconfig_test

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

func TestFromEnvClientIDMetadata(t *testing.T) {
	t.Run("CLIENT_ID_METADATA_ENABLED를 설정하지 않으면 토큰 엔드포인트를 policy 서비스로 보내지 않는다", func(t *testing.T) {
		setEnv(t, nil)
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.False(t, s.ClientIDMetadata)
	})
	t.Run("CLIENT_ID_METADATA_ENABLED=true면 토큰 엔드포인트도 policy 서비스를 거친다", func(t *testing.T) {
		setEnv(t, map[string]string{"CLIENT_ID_METADATA_ENABLED": "true"})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.True(t, s.ClientIDMetadata)
	})
	t.Run("CLIENT_ID_METADATA_ENABLED를 읽을 수 없으면 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
		setEnv(t, map[string]string{"CLIENT_ID_METADATA_ENABLED": "on"})
		_, err := envoyconfig.FromEnv()
		require.ErrorContains(t, err, "CLIENT_ID_METADATA_ENABLED")
	})
}

func TestFromEnvClientMetadataProxy(t *testing.T) {
	for value, want := range map[string]string{
		"": "127.0.0.1:4750", "10.0.0.7:3128": "10.0.0.7:3128", "[2001:4860::1]:3128": "[2001:4860::1]:3128",
	} {
		t.Run("CLIENT_ID_METADATA_PROXY가 "+strconv.Quote(value)+"이면 클라이언트 정보 리스너는 "+want+"의 프록시를 거친다", func(t *testing.T) {
			setEnv(t, map[string]string{"CLIENT_ID_METADATA_ENABLED": "true", "CLIENT_ID_METADATA_PROXY": value})
			s, err := envoyconfig.FromEnv()
			require.NoError(t, err)
			require.Equal(t, want, s.ClientMetadataProxy)
		})
	}
	for _, value := range []string{
		"proxy.example.net:3128", "localhost:4750", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:65536", ":4750", "http://127.0.0.1:4750",
		"[fe80::1%eth0]:4750", "127.0.0.1:4750 ",
	} {
		t.Run("CLIENT_ID_METADATA_PROXY가 "+strconv.Quote(value)+"이면 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			setEnv(t, map[string]string{"CLIENT_ID_METADATA_ENABLED": "true", "CLIENT_ID_METADATA_PROXY": value})
			_, err := envoyconfig.FromEnv()
			require.ErrorContains(t, err, "CLIENT_ID_METADATA_PROXY가 IP 주소와 포트")
		})
	}
	t.Run("CLIENT_ID_METADATA_ENABLED가 꺼져 있으면 CLIENT_ID_METADATA_PROXY를 확인하지 않는다", func(t *testing.T) {
		setEnv(t, map[string]string{"CLIENT_ID_METADATA_PROXY": "proxy.example.net:3128"})
		_, err := envoyconfig.FromEnv()
		require.NoError(t, err)
	})
}

func TestFromEnvResolver(t *testing.T) {
	const resolver, newDomains = "https://dns.example.net/dns-query", "https://new.example.net:8443/q?x=1"
	for _, c := range []struct{ name, enabled, resolver, newDomains string }{
		{"CLIENT_ID_METADATA_ENABLED를 켜면 두 DNS over HTTPS 주소를 읽는다", "true", resolver, newDomains},
		{"CLIENT_ID_METADATA_ENABLED가 꺼져 있으면 두 DNS over HTTPS 주소를 쓰지 않는다", "false", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			setEnv(t, map[string]string{"CLIENT_ID_METADATA_ENABLED": c.enabled,
				"CLIENT_ID_METADATA_RESOLVER": resolver, "CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER": newDomains})
			s, err := envoyconfig.FromEnv()
			require.NoError(t, err)
			require.Equal(t, c.resolver, s.Resolver)
			require.Equal(t, c.newDomains, s.NewDomainResolver)
		})
	}
}
