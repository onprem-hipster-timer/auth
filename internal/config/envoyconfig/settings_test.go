package envoyconfig_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// setEnv는 Envoy 설정 환경 변수를 모두 비우고 values로 설정한다.
func setEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, v := range envvar.Config {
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

func TestFromEnvForwardHeaders(t *testing.T) {
	t.Run("쉼표로 구분한 클라이언트 주소 헤더 이름을 소문자로 읽는다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_FORWARD_HEADERS": " True-Client-IP , x-real-ip"})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Len(t, s.ForwardHeaders, 2)
		require.True(t, s.ForwardHeaders["true-client-ip"])
		require.True(t, s.ForwardHeaders["x-real-ip"])
	})
	t.Run("목록에 없는 이름이 있으면 이유를 담은 오류를 반환한다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_FORWARD_HEADERS": "x-forwarded-for,x-other"})
		_, err := envoyconfig.FromEnv()
		require.Error(t, err)
		require.Equal(t, `KRATOS_FORWARD_HEADERS를 읽을 수 없음: 클라이언트 주소 헤더가 아님: "x-other"`, err.Error())
	})
}

func TestFromEnvAdmin(t *testing.T) {
	jwt := map[string]string{
		"ADMIN_JWT_ISSUER": "https://issuer.example.com", "ADMIN_JWT_JWKS_URI": "https://issuer.example.com/jwks.json",
		"ADMIN_JWT_AUDIENCE": "auth-admin", "ADMIN_JWT_SUBJECTS": "app-server, batch",
	}
	t.Run("AUTH_ADMIN_LISTEN을 설정하면 관리 리스너를 켠다", func(t *testing.T) {
		setEnv(t, map[string]string{"AUTH_ADMIN_LISTEN": "10.0.0.5:8081"})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.True(t, s.AdminListener)
		require.Nil(t, s.AdminJWT)
	})
	t.Run("토큰 변수를 모두 설정하면 sub 목록을 앞뒤 공백을 제거해 읽는다", func(t *testing.T) {
		setEnv(t, jwt)
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.False(t, s.AdminListener)
		require.NotNil(t, s.AdminJWT)
		require.Equal(t, "https://issuer.example.com", s.AdminJWT.Issuer)
		require.Equal(t, "auth-admin", s.AdminJWT.Audience)
		require.Len(t, s.AdminJWT.Subjects, 2)
		require.Equal(t, "batch", s.AdminJWT.Subjects[1])
	})
	for name := range jwt {
		t.Run(name+"만 비우면 오류를 반환한다", func(t *testing.T) {
			partial := map[string]string{}
			for k, v := range jwt {
				if k != name {
					partial[k] = v
				}
			}
			setEnv(t, partial)
			_, err := envoyconfig.FromEnv()
			require.Error(t, err)
			require.Contains(t, err.Error(), "모두")
		})
	}
	for _, c := range []struct{ name, key, value string }{
		{"JWKS 주소가 ftp이면", "ADMIN_JWT_JWKS_URI", "ftp://issuer.example.com/jwks.json"},
		{"JWKS 주소에 호스트가 없으면", "ADMIN_JWT_JWKS_URI", "https:///jwks.json"},
		{"JWKS 주소에 사용자 정보가 있으면", "ADMIN_JWT_JWKS_URI", "https://u:p@issuer.example.com/jwks.json"},
		{"sub에 빈 항목이 있으면", "ADMIN_JWT_SUBJECTS", "app-server,,batch"},
	} {
		t.Run(c.name+" 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			values := map[string]string{}
			for k, v := range jwt {
				values[k] = v
			}
			values[c.key] = c.value
			setEnv(t, values)
			_, err := envoyconfig.FromEnv()
			require.Error(t, err)
			require.Contains(t, err.Error(), c.key)
		})
	}
}
