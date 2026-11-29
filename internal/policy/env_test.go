package policy

import "testing"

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
