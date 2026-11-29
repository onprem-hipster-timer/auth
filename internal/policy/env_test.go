package policy

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEnvVarValue(t *testing.T) {
	v := EnvVar{Name: "POLICY_TEST_VALUE", Default: "기본"}
	t.Run("변수가 없으면 Default를 돌려준다", func(t *testing.T) {
		if got := v.Value(); got != "기본" {
			t.Fatalf("값 %q", got)
		}
	})
	t.Run("변수를 빈 값으로 두면 빈 값을 돌려준다", func(t *testing.T) {
		t.Setenv(v.Name, "")
		if got := v.Value(); got != "" {
			t.Fatalf("값 %q", got)
		}
	})
	t.Run("변수에 값이 있으면 그 값을 돌려준다", func(t *testing.T) {
		t.Setenv(v.Name, "x")
		if got := v.Value(); got != "x" {
			t.Fatalf("값 %q", got)
		}
	})
}

func TestEnvVarBool(t *testing.T) {
	v := EnvVar{Name: "POLICY_TEST_BOOL", Default: "true"}
	for _, c := range []struct {
		name, value string
		want        bool
	}{
		{"변수를 빈 값으로 두면 Default를 읽는다", "", true},
		{"변수가 false면 false다", "false", false},
		{"변수가 0이면 false다", "0", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(v.Name, c.value)
			if got, err := v.Bool(); err != nil || got != c.want {
				t.Fatalf("값 %v, 오류 %v", got, err)
			}
		})
	}
	t.Run("변수가 없으면 Default를 읽는다", func(t *testing.T) {
		if got, err := v.Bool(); err != nil || !got {
			t.Fatalf("값 %v, 오류 %v", got, err)
		}
	})
	t.Run("읽을 수 없는 값이면 오류를 돌려준다", func(t *testing.T) {
		t.Setenv(v.Name, "yes")
		if _, err := v.Bool(); err == nil {
			t.Fatal("오류 없음")
		}
	})
}

func TestEnvVarPositiveInt(t *testing.T) {
	v := EnvVar{Name: "POLICY_TEST_INT", Default: "7"}
	t.Run("변수가 없으면 Default를 읽는다", func(t *testing.T) {
		if got, err := v.PositiveInt(); err != nil || got != 7 {
			t.Fatalf("값 %d, 오류 %v", got, err)
		}
	})
	for _, c := range []struct {
		value string
		want  int
	}{{"", 7}, {"1", 1}, {"120", 120}} {
		t.Run("변수가 "+strconv.Quote(c.value)+"이면 "+strconv.Itoa(c.want)+"을 반환한다", func(t *testing.T) {
			t.Setenv(v.Name, c.value)
			if got, err := v.PositiveInt(); err != nil || got != c.want {
				t.Fatalf("값 %d, 오류 %v", got, err)
			}
		})
	}
	for _, value := range []string{"0", "-1", "1.5", "abc", " 5"} {
		t.Run("변수가 "+strconv.Quote(value)+"이면 오류를 반환한다", func(t *testing.T) {
			t.Setenv(v.Name, value)
			if got, err := v.PositiveInt(); err == nil {
				t.Fatalf("값 %d, 오류 없음", got)
			}
		})
	}
}

func TestLimitsFromEnv(t *testing.T) {
	t.Run("변수가 없으면 DefaultLimits를 반환한다", func(t *testing.T) {
		if got, err := LimitsFromEnv(); err != nil || got != DefaultLimits {
			t.Fatalf("값 %+v, 오류 %v", got, err)
		}
	})
	t.Run("설정한 횟수와 집계 기간(초)을 반환한다", func(t *testing.T) {
		t.Setenv(RateLimitPerIPEnv.Name, "100")
		t.Setenv(RateLimitPerIdentifierEnv.Name, "3")
		t.Setenv(RateLimitPerIdentityEnv.Name, "4")
		t.Setenv(RateLimitWindowEnv.Name, "300")
		want := Limits{PerIP: 100, PerIdentifier: 3, PerIdentity: 4, Window: 300 * time.Second}
		if got, err := LimitsFromEnv(); err != nil || got != want {
			t.Fatalf("값 %+v, 오류 %v", got, err)
		}
	})
	for _, v := range []EnvVar{RateLimitPerIPEnv, RateLimitPerIdentifierEnv, RateLimitPerIdentityEnv, RateLimitWindowEnv} {
		t.Run(v.Name+"가 0이면 변수 이름이 담긴 오류를 반환한다", func(t *testing.T) {
			t.Setenv(v.Name, "0")
			if _, err := LimitsFromEnv(); err == nil || !strings.Contains(err.Error(), v.Name) {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}

func TestComposePassesEnvVars(t *testing.T) {
	compose, err := os.ReadFile("../../deploy/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for service, vars := range map[string][]EnvVar{"policy": EnvVars, "config": ConfigEnvVars} {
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
