package envoyconfigtest

import (
	"strings"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/policy"

	"github.com/onprem-hipster-timer/auth/internal/envoyconfig"
)

// setEnv는 Envoy 설정 환경 변수를 모두 비우고 values로 설정한다.
func setEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, v := range policy.ConfigEnvVars {
		t.Setenv(v.Name, values[v.Name])
	}
}

func TestFromEnvOrigin(t *testing.T) {
	t.Run("두 변수가 모두 없으면 빈 Settings를 반환한다", func(t *testing.T) {
		setEnv(t, nil)
		if s, err := envoyconfig.FromEnv(); err != nil || s.OriginHeader != "" || s.OriginValue != "" {
			t.Fatalf("%+v %v", s, err)
		}
	})
	t.Run("헤더 이름은 소문자로 바꾸고 값은 그대로 사용한다", func(t *testing.T) {
		setEnv(t, map[string]string{"ORIGIN_HEADER_NAME": " X-Origin-Verify ", "ORIGIN_HEADER_VALUE": "AbC123"})
		if s, err := envoyconfig.FromEnv(); err != nil || s.OriginHeader != "x-origin-verify" || s.OriginValue != "AbC123" {
			t.Fatalf("%+v %v", s, err)
		}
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
			if err == nil || !strings.Contains(err.Error(), c.mention) || strings.Contains(err.Error(), "secret") ||
				strings.Contains(err.Error(), "\n") {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}

func TestFromEnvCORS(t *testing.T) {
	t.Run("쉼표로 구분한 출처를 앞뒤 공백을 제거해 순서대로 읽는다", func(t *testing.T) {
		setEnv(t, map[string]string{"CORS_ALLOWED_ORIGINS": " https://app.example.com , http://localhost:3100"})
		s, err := envoyconfig.FromEnv()
		if err != nil || len(s.CORSOrigins) != 2 || s.CORSOrigins[0] != "https://app.example.com" || s.CORSOrigins[1] != "http://localhost:3100" {
			t.Fatalf("%+v %v", s, err)
		}
	})
	t.Run("설정하지 않으면 출처가 없다", func(t *testing.T) {
		setEnv(t, nil)
		if s, err := envoyconfig.FromEnv(); err != nil || s.CORSOrigins != nil {
			t.Fatalf("%+v %v", s, err)
		}
	})
	for _, item := range []string{
		"https://app.example.com/", "https://app.example.com/path", "https://app.example.com?x=1", "app.example.com",
		"ftp://app.example.com", "https://user@app.example.com", "https://App.example.com", "*", "https://a.example.com,,https://b.example.com",
	} {
		t.Run(item+"는 출처 형식이 아니므로 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			setEnv(t, map[string]string{"CORS_ALLOWED_ORIGINS": item})
			if _, err := envoyconfig.FromEnv(); err == nil || !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}

func TestFromEnvForwardHeaders(t *testing.T) {
	t.Run("쉼표로 구분한 클라이언트 주소 헤더 이름을 소문자로 읽는다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_FORWARD_HEADERS": " True-Client-IP , x-real-ip"})
		s, err := envoyconfig.FromEnv()
		if err != nil || len(s.ForwardHeaders) != 2 || !s.ForwardHeaders["true-client-ip"] || !s.ForwardHeaders["x-real-ip"] {
			t.Fatalf("%+v %v", s, err)
		}
	})
	t.Run("목록에 없는 이름이 있으면 이유를 담은 오류를 반환한다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_FORWARD_HEADERS": "x-forwarded-for,x-other"})
		_, err := envoyconfig.FromEnv()
		if err == nil || err.Error() != `KRATOS_FORWARD_HEADERS를 읽을 수 없음: 클라이언트 주소 헤더가 아님: "x-other"` {
			t.Fatalf("오류 %v", err)
		}
	})
}

func TestFromEnvAdmin(t *testing.T) {
	jwt := map[string]string{
		"ADMIN_JWT_ISSUER": "https://issuer.example.com", "ADMIN_JWT_JWKS_URI": "https://issuer.example.com/jwks.json",
		"ADMIN_JWT_AUDIENCE": "auth-admin", "ADMIN_JWT_SUBJECTS": "app-server, batch",
	}
	t.Run("AUTH_ADMIN_LISTEN을 설정하면 관리 리스너를 켠다", func(t *testing.T) {
		setEnv(t, map[string]string{"AUTH_ADMIN_LISTEN": "10.0.0.5:8081"})
		if s, err := envoyconfig.FromEnv(); err != nil || !s.AdminListener || s.AdminJWT != nil {
			t.Fatalf("%+v %v", s, err)
		}
	})
	t.Run("토큰 변수를 모두 설정하면 sub 목록을 앞뒤 공백을 제거해 읽는다", func(t *testing.T) {
		setEnv(t, jwt)
		s, err := envoyconfig.FromEnv()
		if err != nil || s.AdminListener || s.AdminJWT == nil || s.AdminJWT.Issuer != "https://issuer.example.com" ||
			s.AdminJWT.Audience != "auth-admin" || len(s.AdminJWT.Subjects) != 2 || s.AdminJWT.Subjects[1] != "batch" {
			t.Fatalf("%+v %v", s.AdminJWT, err)
		}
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
			if _, err := envoyconfig.FromEnv(); err == nil || !strings.Contains(err.Error(), "모두") {
				t.Fatalf("오류 %v", err)
			}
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
			if _, err := envoyconfig.FromEnv(); err == nil || !strings.Contains(err.Error(), c.key) {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}
