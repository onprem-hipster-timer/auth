package policytest

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/envvar"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func TestLimitsFromEnv(t *testing.T) {
	t.Run("변수가 없으면 DefaultLimits를 반환한다", func(t *testing.T) {
		if got, err := policy.LimitsFromEnv(); err != nil || got != policy.DefaultLimits {
			t.Fatalf("값 %+v, 오류 %v", got, err)
		}
	})
	t.Run("설정한 횟수와 집계 기간(초)을 반환한다", func(t *testing.T) {
		t.Setenv(envvar.RateLimitPerIP.Name, "100")
		t.Setenv(envvar.RateLimitPerIdentifier.Name, "3")
		t.Setenv(envvar.RateLimitPerIdentity.Name, "4")
		t.Setenv(envvar.RateLimitWindow.Name, "300")
		want := policy.Limits{PerIP: 100, PerIdentifier: 3, PerIdentity: 4, Window: 300 * time.Second}
		if got, err := policy.LimitsFromEnv(); err != nil || got != want {
			t.Fatalf("값 %+v, 오류 %v", got, err)
		}
	})
	for _, v := range []envvar.Var{envvar.RateLimitPerIP, envvar.RateLimitPerIdentifier, envvar.RateLimitPerIdentity, envvar.RateLimitWindow} {
		t.Run(v.Name+"가 0이면 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			t.Setenv(v.Name, "0")
			if _, err := policy.LimitsFromEnv(); err == nil || !strings.Contains(err.Error(), v.Name) {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}

func TestComposePassesEnvVars(t *testing.T) {
	compose, err := os.ReadFile("../../../deploy/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// config는 policy 서비스가 읽는 값도 검사하므로 둘 다 전달받는다
	config := append(slices.Clone(envvar.Policy), envvar.Config...)
	for service, vars := range map[string][]envvar.Var{"policy": envvar.Policy, "config": config} {
		environment := composeService(string(compose), service)
		for _, v := range vars {
			t.Run(v.Name+"를 deploy/compose.yaml의 "+service+" 서비스가 전달하고 기본값이 Default와 같다", func(t *testing.T) {
				def, ok := passedDefault(environment, v.Name)
				if !ok {
					t.Fatalf("%s 서비스에 %s: ${%s:-...} 줄이 없음", service, v.Name, v.Name)
				}
				if def != "" && def != v.Default {
					t.Fatalf("Compose 기본값 %q, Default %q", def, v.Default)
				}
			})
		}
	}
}

// composeService는 Compose 파일에서 name 서비스 항목의 줄이다.
func composeService(compose, name string) []string {
	var lines []string
	in := false
	for line := range strings.Lines(compose) {
		line = strings.TrimRight(line, "\n")
		switch {
		case line == "  "+name+":":
			in = true
		case in && strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   "):
			return lines
		case in:
			lines = append(lines, line)
		}
	}
	return lines
}

// passedDefault는 lines에서 "NAME: ${NAME:-기본값}" 줄의 기본값이다. 줄이 없으면 ok가 false다.
func passedDefault(lines []string, name string) (def string, ok bool) {
	prefix := name + ": ${" + name + ":-"
	for _, line := range lines {
		if rest, found := strings.CutPrefix(strings.TrimSpace(line), prefix); found {
			return strings.TrimSuffix(rest, "}"), true
		}
	}
	return "", false
}
