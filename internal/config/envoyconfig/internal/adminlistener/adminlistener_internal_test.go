package adminlistener

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/accesslog"
)

func TestManager(t *testing.T) {
	t.Run("관리 리스너는 받은 경로를 담는 필터를 맨 앞에 두고 같은 형식의 접근 로그를 리스너 이름과 함께 남긴다", func(t *testing.T) {
		m := Manager()
		require.Equal(t, Name, m.GetStatPrefix())
		require.Equal(t, accesslog.PathRecorder().GetName(), m.GetHttpFilters()[0].GetName())
		require.Len(t, m.GetAccessLog(), 1)
		require.Equal(t, accesslog.Config(Name)[0].String(), m.GetAccessLog()[0].String())
	})
}
