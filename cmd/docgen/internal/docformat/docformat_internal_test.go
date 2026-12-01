package docformat

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCollapsed(t *testing.T) {
	t.Run("제목의 큰따옴표는 바꾸고 다른 위치는 코드 블록 앞 줄에 적으며 내용은 네 칸 들여 쓴다", func(t *testing.T) {
		got := Collapsed(`a "b"(c)`, []string{"`d`", "`e`"}, "jsonnet", "x\n\n  y\n")
		want := "??? note \"a &quot;b&quot;(c)\"\n\n    이 Jsonnet을 함께 쓰는 위치 `d`, `e`\n\n    ```jsonnet\n    x\n\n      y\n    ```\n"
		require.Equal(t, want, got)
	})
}
