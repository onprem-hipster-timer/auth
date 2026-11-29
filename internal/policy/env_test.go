package policy

import (
	"os"
	"strings"
	"testing"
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

func TestComposePassesEnvVars(t *testing.T) {
	compose, err := os.ReadFile("../../deploy/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	environment := policyService(string(compose))
	for _, v := range EnvVars {
		t.Run(v.Name+"를 deploy/compose.yaml의 policy 서비스가 전달하고 기본값이 Default와 같다", func(t *testing.T) {
			def, ok := passedDefault(environment, v.Name)
			if !ok {
				t.Fatalf("policy 서비스에 %s: ${%s:-...} 줄이 없음", v.Name, v.Name)
			}
			if def != "" && def != v.Default {
				t.Fatalf("Compose 기본값 %q, Default %q", def, v.Default)
			}
		})
	}
}

// policyService는 Compose 파일에서 policy 서비스 항목의 줄이다.
func policyService(compose string) []string {
	var lines []string
	in := false
	for line := range strings.Lines(compose) {
		line = strings.TrimRight(line, "\n")
		switch {
		case line == "  policy:":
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
