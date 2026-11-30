package extproctest

import (
	"os"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/envvar"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// clearServerEnv는 policy 서비스 환경 변수를 모두 제거한다(테스트가 끝나면 되돌린다).
func clearServerEnv(t *testing.T) {
	t.Helper()
	for _, v := range envvar.Policy {
		t.Setenv(v.Name, "")
		if err := os.Unsetenv(v.Name); err != nil {
			t.Fatal(err)
		}
	}
}

func TestServerFromEnvError(t *testing.T) {
	for _, c := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{"RATE_LIMIT_ENABLED를 읽을 수 없으면", map[string]string{"RATE_LIMIT_ENABLED": "yes"},
			`RATE_LIMIT_ENABLED를 읽을 수 없음: strconv.ParseBool: parsing "yes": invalid syntax`},
		{"요청 제한 횟수를 읽을 수 없으면", map[string]string{"RATE_LIMIT_PER_IP": "abc"},
			`요청 제한 설정을 읽을 수 없음: RATE_LIMIT_PER_IP: strconv.Atoi: parsing "abc": invalid syntax`},
		{"집계 기간이 0이면", map[string]string{"RATE_LIMIT_WINDOW_SECONDS": "0"},
			`요청 제한 설정을 읽을 수 없음: RATE_LIMIT_WINDOW_SECONDS: 1보다 작은 값: 0`},
		{"GUEST_ENABLED를 읽을 수 없으면", map[string]string{"GUEST_ENABLED": "on"},
			`GUEST_ENABLED를 읽을 수 없음: strconv.ParseBool: parsing "on": invalid syntax`},
		{"게스트 기능을 켜고 TURNSTILE_SECRET_KEY가 없으면", map[string]string{"GUEST_ENABLED": "true"},
			`GUEST_ENABLED=true에는 TURNSTILE_SECRET_KEY 값이 필요함`},
		{"게스트 기능을 켜고 KRATOS_GUEST_SCHEMA_ID가 비어 있으면",
			map[string]string{"GUEST_ENABLED": "1", "TURNSTILE_SECRET_KEY": "key", "KRATOS_GUEST_SCHEMA_ID": ""},
			`GUEST_ENABLED=true에는 KRATOS_GUEST_SCHEMA_ID를 빈 값으로 둘 수 없음`},
		{"MAIL_SUBMIT_HOOK_HEADER에 콜론이 없으면", map[string]string{"MAIL_SUBMIT_HOOK_HEADER": "X-Key"},
			`MAIL_SUBMIT_HOOK_HEADER를 읽을 수 없음: 헤더는 "이름: 값" 꼴이어야 함`},
		{"CLIENT_IP_HEADER가 헤더 이름이 아니면", map[string]string{"CLIENT_IP_HEADER": "x client"},
			`CLIENT_IP_HEADER를 읽을 수 없음: 헤더 이름이 아님: "x client"`},
	} {
		t.Run(c.name+" 이유를 담은 오류를 반환한다", func(t *testing.T) {
			clearServerEnv(t)
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			if s, err := extproc.ServerFromEnv(); err == nil || err.Error() != c.want {
				t.Fatalf("설정 %+v, 오류 %v", s, err)
			}
		})
	}
}

func TestServerFromEnv(t *testing.T) {
	t.Run("변수가 없으면 요청 제한은 DefaultLimits로 켜고 게스트 규칙은 끈다", func(t *testing.T) {
		clearServerEnv(t)
		s, err := extproc.ServerFromEnv()
		if err != nil {
			t.Fatal(err)
		}
		if s.Rules.Counter == nil || s.Rules.Limits != policy.DefaultLimits || s.Rules.Guest != nil || s.Courier == nil {
			t.Fatalf("설정 %+v", s)
		}
	})
	t.Run("RATE_LIMIT_ENABLED=false면 요청 제한 횟수를 읽지 않는다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.RateLimitEnabled.Name, "false")
		t.Setenv(envvar.RateLimitPerIP.Name, "abc")
		if s, err := extproc.ServerFromEnv(); err != nil || s.Rules.Counter != nil {
			t.Fatalf("설정 %+v, 오류 %v", s, err)
		}
	})
	t.Run("GUEST_ENABLED=true와 TURNSTILE_SECRET_KEY를 설정하면 게스트 규칙을 켠다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.GuestEnabled.Name, "true")
		t.Setenv(envvar.TurnstileSecretKey.Name, "key")
		if s, err := extproc.ServerFromEnv(); err != nil || s.Rules.Guest == nil || s.Rules.Guest.SchemaID != "guest" {
			t.Fatalf("설정 %+v, 오류 %v", s, err)
		}
	})
}
