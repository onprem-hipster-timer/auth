package envoyconfig

import (
	"strings"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/policy"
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
		if s, err := FromEnv(); err != nil || s.OriginHeader != "" || s.OriginValue != "" {
			t.Fatalf("%+v %v", s, err)
		}
	})
	t.Run("헤더 이름은 소문자로 바꾸고 값은 그대로 사용한다", func(t *testing.T) {
		setEnv(t, map[string]string{"ORIGIN_HEADER_NAME": " X-Origin-Verify ", "ORIGIN_HEADER_VALUE": "AbC123"})
		if s, err := FromEnv(); err != nil || s.OriginHeader != "x-origin-verify" || s.OriginValue != "AbC123" {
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
			_, err := FromEnv()
			if err == nil || !strings.Contains(err.Error(), c.mention) || strings.Contains(err.Error(), "secret") ||
				strings.Contains(err.Error(), "\n") {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}
