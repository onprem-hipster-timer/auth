package envvar_test

import (
	"strconv"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/envvar"
)

func TestVarValue(t *testing.T) {
	v := envvar.Var{Name: "POLICY_TEST_VALUE", Default: "기본"}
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

func TestVarPositiveInt(t *testing.T) {
	v := envvar.Var{Name: "POLICY_TEST_INT", Default: "7"}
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
