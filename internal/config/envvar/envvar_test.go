package envvar_test

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

func TestVarValue(t *testing.T) {
	v := envvar.Var{Name: "POLICY_TEST_VALUE", Default: "기본"}
	t.Run("변수가 없으면 Default를 돌려준다", func(t *testing.T) {
		require.Equal(t, "기본", v.Value())
	})
	t.Run("변수를 빈 값으로 두면 Default를 돌려준다", func(t *testing.T) {
		t.Setenv(v.Name, "")
		require.Equal(t, "기본", v.Value())
	})
	t.Run("변수에 값이 있으면 그 값을 돌려준다", func(t *testing.T) {
		t.Setenv(v.Name, "x")
		require.Equal(t, "x", v.Value())
	})
}

func TestVarBool(t *testing.T) {
	v := envvar.Var{Name: "POLICY_TEST_BOOL", Default: "true"}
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
			got, err := v.Bool()
			require.NoError(t, err)
			require.Equal(t, c.want, got)
		})
	}
	t.Run("변수가 없으면 Default를 읽는다", func(t *testing.T) {
		got, err := v.Bool()
		require.NoError(t, err)
		require.True(t, got)
	})
	t.Run("읽을 수 없는 값이면 오류를 돌려준다", func(t *testing.T) {
		t.Setenv(v.Name, "yes")
		_, err := v.Bool()
		require.Error(t, err)
	})
}

func TestVarPositiveInt(t *testing.T) {
	v := envvar.Var{Name: "POLICY_TEST_INT", Default: "7"}
	t.Run("변수가 없으면 Default를 읽는다", func(t *testing.T) {
		got, err := v.PositiveInt()
		require.NoError(t, err)
		require.Equal(t, 7, got)
	})
	for _, c := range []struct {
		value string
		want  int
	}{{"", 7}, {"1", 1}, {"120", 120}} {
		t.Run("변수가 "+strconv.Quote(c.value)+"이면 "+strconv.Itoa(c.want)+"을 반환한다", func(t *testing.T) {
			t.Setenv(v.Name, c.value)
			got, err := v.PositiveInt()
			require.NoError(t, err)
			require.Equal(t, c.want, got)
		})
	}
	for _, value := range []string{"0", "-1", "1.5", "abc", " 5"} {
		t.Run("변수가 "+strconv.Quote(value)+"이면 오류를 반환한다", func(t *testing.T) {
			t.Setenv(v.Name, value)
			got, err := v.PositiveInt()
			require.Error(t, err, "값 %d", got)
		})
	}
}

func TestComposePassesEnvVars(t *testing.T) {
	compose, err := os.ReadFile("../../../deploy/compose.yaml")
	require.NoError(t, err)
	// config는 policy 서비스가 읽는 값도 검사하므로 둘 다 전달받는다
	// 지원하지 않는 변수도 전달받아 값이 있으면 실행되지 않는다
	config := slices.Concat(envvar.Policy, envvar.Config, envvar.Removed)
	for service, vars := range map[string][]envvar.Var{"policy": envvar.Policy, "config": config} {
		environment := composeService(string(compose), service)
		for _, v := range vars {
			t.Run(v.Name+"를 deploy/compose.yaml의 "+service+" 서비스가 전달하고 기본값이 Default와 같다", func(t *testing.T) {
				def, ok := passedDefault(environment, v.Name)
				require.True(t, ok, "%s 서비스에 %s: ${%s:-...} 줄이 없음", service, v.Name, v.Name)
				if def != "" {
					require.Equal(t, v.Default, def, "Compose 기본값과 Default")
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
