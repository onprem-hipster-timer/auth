package apierror_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
)

func TestReadyCatalog(t *testing.T) {
	tests := []struct {
		name string
		got  apierror.Response
		want apierror.Response
	}{
		{"대상 하나의 NotReady", apierror.NotReady.Response(map[string]string{"kratos": apierror.TargetNotReady}),
			apierror.Response{http.StatusServiceUnavailable, `{"errors":{"kratos":"준비되지 않았습니다."}}`}},
		{"대상 셋의 NotReady", apierror.NotReady.Response(map[string]string{
			"policy": apierror.TargetUnreachable, "hydra": apierror.TargetTimedOut, "kratos": apierror.TargetNotReady,
		}), apierror.Response{http.StatusServiceUnavailable, `{"errors":{"hydra":"제한 시간 안에 답하지 않았습니다.",` +
			`"kratos":"준비되지 않았습니다.","policy":"연결할 수 없습니다."}}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name+"의 상태와 본문은 정해 둔 값 그대로고 대상은 이름순이다", func(t *testing.T) {
			assert.Equal(t, tt.want, tt.got)
		})
	}
	t.Run("같은 대상과 이유로 만든 본문은 매번 같다", func(t *testing.T) {
		reasons := map[string]string{
			"policy": apierror.TargetUnreachable, "hook-client": apierror.TargetUnreachable, "smokescreen": apierror.TargetTimedOut,
			"kratos": apierror.TargetNotReady, "hydra": apierror.TargetNotReady,
		}
		first := apierror.NotReady.Response(reasons)
		for range 50 {
			assert.Equal(t, first, apierror.NotReady.Response(reasons))
		}
	})
}
