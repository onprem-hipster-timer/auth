package envvar_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

func TestVarItems(t *testing.T) {
	v := envvar.Var{Name: "POLICY_TEST_ITEMS"}
	for _, c := range []struct {
		name, value string
		want        []string
	}{
		{"변수를 빈 값으로 두면 항목이 없다", "", nil},
		{"쉼표로 나눈 항목의 앞뒤 공백을 뺀다", " a , b", []string{"a", "b"}},
		{"쉼표로 끝나면 마지막 항목은 빈 문자열이다", "a,", []string{"a", ""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(v.Name, c.value)
			require.Equal(t, c.want, slices.Collect(v.Items()))
		})
	}
}
