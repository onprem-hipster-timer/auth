package envoyconfig_test

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// setEnv는 Envoy 설정 환경 변수를 모두 비우고 values로 설정한다.
func setEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, v := range slices.Concat(envvar.Config, envvar.Removed) {
		t.Setenv(v.Name, values[v.Name])
	}
}

func TestFromEnvOrigin(t *testing.T) {
	t.Run("두 변수가 모두 없으면 빈 Settings를 반환한다", func(t *testing.T) {
		setEnv(t, nil)
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Empty(t, s.OriginHeader)
		require.Empty(t, s.OriginValue)
	})
	t.Run("헤더 이름은 소문자로 바꾸고 값은 그대로 사용한다", func(t *testing.T) {
		setEnv(t, map[string]string{"ORIGIN_HEADER_NAME": " X-Origin-Verify ", "ORIGIN_HEADER_VALUE": "AbC123"})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, "x-origin-verify", s.OriginHeader)
		require.Equal(t, "AbC123", s.OriginValue)
	})
	for _, c := range []struct{ name, header, value, mention string }{
		{"이름만 설정하면", "x-origin-verify", "", "함께"},
		{"값만 설정하면", "", "secret-value-1", "함께"},
		{"이름이 헤더 이름이 아니면", "x origin", "secret-value-1", "헤더 이름"},
		{"이름이 가상 헤더이면", ":path", "secret-value-1", "헤더 이름"},
		{"값에 줄바꿈이 있으면", "x-origin-verify", "secret\nvalue", "헤더 값"},
		{"값 앞뒤에 공백이 있으면", "x-origin-verify", " secret-value-1", "헤더 값"},
	} {
		t.Run(c.name+" 값이 들어 있지 않은 오류를 반환한다", func(t *testing.T) {
			setEnv(t, map[string]string{"ORIGIN_HEADER_NAME": c.header, "ORIGIN_HEADER_VALUE": c.value})
			_, err := envoyconfig.FromEnv()
			require.Error(t, err)
			require.Contains(t, err.Error(), c.mention)
			require.NotContains(t, err.Error(), "secret")
			require.NotContains(t, err.Error(), "\n")
		})
	}
}

func TestFromEnvCORS(t *testing.T) {
	t.Run("쉼표로 구분한 출처를 앞뒤 공백을 제거해 순서대로 읽는다", func(t *testing.T) {
		setEnv(t, map[string]string{"CORS_ALLOWED_ORIGINS": " https://app.example.com , http://localhost:3100"})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Len(t, s.CORSOrigins, 2)
		require.Equal(t, "https://app.example.com", s.CORSOrigins[0])
		require.Equal(t, "http://localhost:3100", s.CORSOrigins[1])
	})
	t.Run("설정하지 않으면 출처가 없다", func(t *testing.T) {
		setEnv(t, nil)
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Nil(t, s.CORSOrigins)
	})
	for _, item := range []string{
		"https://app.example.com/", "https://app.example.com/path", "https://app.example.com?x=1", "app.example.com",
		"ftp://app.example.com", "https://user@app.example.com", "https://App.example.com", "*", "https://a.example.com,,https://b.example.com",
	} {
		t.Run(item+"는 출처 형식이 아니므로 값을 담지 않고 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			setEnv(t, map[string]string{"CORS_ALLOWED_ORIGINS": item})
			_, err := envoyconfig.FromEnv()
			require.Error(t, err)
			require.Contains(t, err.Error(), "CORS_ALLOWED_ORIGINS")
			require.NotContains(t, err.Error(), item)
		})
	}
}

func TestFromEnvTrustedProxyHops(t *testing.T) {
	t.Run("설정하지 않으면 앞단 프록시 수는 0이다", func(t *testing.T) {
		setEnv(t, nil)
		for _, v := range envvar.Config {
			require.NoError(t, os.Unsetenv(v.Name))
		}
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Zero(t, s.TrustedProxyHops)
	})
	for value, want := range map[string]uint32{"": 0, "0": 0, "1": 1, "2": 2, "10": 10} {
		t.Run("TRUSTED_PROXY_HOPS="+value+"이면 앞단 프록시 수를 읽는다", func(t *testing.T) {
			setEnv(t, map[string]string{"TRUSTED_PROXY_HOPS": value})
			s, err := envoyconfig.FromEnv()
			require.NoError(t, err)
			require.Equal(t, want, s.TrustedProxyHops)
		})
	}
	for _, value := range []string{"11", "-1", "+1", " 1", "1.5", "abc", "4294967296"} {
		t.Run("TRUSTED_PROXY_HOPS="+value+"이면 오류를 반환한다", func(t *testing.T) {
			setEnv(t, map[string]string{"TRUSTED_PROXY_HOPS": value})
			_, err := envoyconfig.FromEnv()
			require.EqualError(t, err, "TRUSTED_PROXY_HOPS가 0부터 10까지의 정수가 아님")
		})
	}
}

func TestFromEnvRateLimit(t *testing.T) {
	t.Run("설정하지 않으면 DefaultRateLimit으로 켠다", func(t *testing.T) {
		setEnv(t, nil)
		for _, v := range envvar.Config {
			require.NoError(t, os.Unsetenv(v.Name))
		}
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.NotNil(t, s.RateLimit)
		require.Equal(t, envoyconfig.DefaultRateLimit, *s.RateLimit)
	})
	t.Run("설정한 허용 횟수와 집계 기간(초)을 읽는다", func(t *testing.T) {
		setEnv(t, map[string]string{
			"RATE_LIMIT_ENABLED": "true", "RATE_LIMIT_PER_IP": "100", "RATE_LIMIT_PER_IDENTIFIER": "3", "RATE_LIMIT_WINDOW_SECONDS": "300",
		})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, envoyconfig.RateLimit{PerAddress: 100, PerIdentifier: 3, Window: 300 * time.Second}, *s.RateLimit)
	})
	t.Run("RATE_LIMIT_ENABLED가 false이면 횟수를 읽지 않고 끈다", func(t *testing.T) {
		setEnv(t, map[string]string{"RATE_LIMIT_ENABLED": "false", "RATE_LIMIT_PER_IP": "abc"})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Nil(t, s.RateLimit)
	})
	for _, c := range []struct{ name, value string }{
		{"RATE_LIMIT_ENABLED", "yes"}, {"RATE_LIMIT_PER_IP", "0"}, {"RATE_LIMIT_PER_IP", "abc"},
		{"RATE_LIMIT_PER_IP", "2147483649"}, {"RATE_LIMIT_PER_IDENTIFIER", "0"}, {"RATE_LIMIT_PER_IDENTIFIER", "2147483649"},
		{"RATE_LIMIT_WINDOW_SECONDS", "0"}, {"RATE_LIMIT_WINDOW_SECONDS", "2147483649"},
	} {
		t.Run(c.name+"="+c.value+"이면 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			setEnv(t, map[string]string{"RATE_LIMIT_ENABLED": "true", c.name: c.value})
			_, err := envoyconfig.FromEnv()
			require.Error(t, err)
			require.Contains(t, err.Error(), c.name)
		})
	}
}
