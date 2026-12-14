package route

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestAdminOperations(t *testing.T) {
	routes := AdminOperations(nil)
	t.Run("관리 접두사 하위 요청은 접두사를 떼어 Hydra인 요청은 Hydra 관리 API로, 나머지는 Kratos 관리 API로 전달한다", func(t *testing.T) {
		require.Len(t, routes, len(layout.AdminOperations)+1)
		for i, op := range layout.AdminOperations {
			r := routes[i]
			want := map[bool]string{true: cluster.HydraAdminName, false: cluster.KratosAdminName}[op.Hydra]
			require.Equal(t, want, r.GetRoute().GetCluster(), "경로 %v", r)
			require.Equal(t, "/admin/", r.GetRoute().GetPrefixRewrite(), "경로 %v", r)
			require.Equal(t, layout.AdminPrefix, r.GetMatch().GetPrefix(), "경로 %v", r)
			headers := r.GetMatch().GetHeaders()
			require.Equal(t, op.Method, headers[0].GetStringMatch().GetExact(), "경로 %v", r)
			regex := regexp.MustCompile(headers[1].GetStringMatch().GetSafeRegex().GetRegex())
			require.True(t, regex.MatchString(strings.TrimSuffix(layout.IdentityPrefix, "/")+op.Path), "경로 %v", r)
		}
	})
	t.Run("맨 끝은 관리 접두사 하위의 나머지 요청에 404로 응답하는 경로다", func(t *testing.T) {
		last := routes[len(routes)-1]
		require.Equal(t, layout.AdminPrefix, last.GetMatch().GetPrefix())
		require.Equal(t, uint32(http.StatusNotFound), last.GetDirectResponse().GetStatus())
	})
}
