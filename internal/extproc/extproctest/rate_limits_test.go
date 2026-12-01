package extproctest

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func TestProcessConfiguredLimits(t *testing.T) {
	s, _ := newTestStore()
	limits := policy.Limits{PerIdentifier: 1, Window: 10 * time.Second}
	stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Counter: s, Limits: limits}})
	t.Run("식별자별 허용 횟수를 1로 설정하면 같은 식별자의 두 번째 로그인 제출은 429로 답한다", func(t *testing.T) {
		body := `{"method":"password","identifier":"a@example.com"}`
		resp := submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, body)
		require.NotNil(t, resp.GetRequestBody(), "첫 제출을 거절함: %v", resp)
		resp = submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, body)
		require.Equal(t, 429, int(resp.GetImmediateResponse().GetStatus().GetCode()), "두 번째 제출 응답: %v", resp)
	})
}

func TestProcessLimitStoreError(t *testing.T) {
	t.Run("식별자를 셀 때 저장소가 오류를 돌려주면 로그인 제출을 본문을 받은 뒤 502로 답하며 로그를 한 줄 남긴다", func(t *testing.T) {
		store := &failingStore{fails: func(key string) bool { return strings.Contains(key, " identifier ") }}
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Counter: store, Limits: policy.DefaultLimits}})
		logged := captureLog(t)
		resp := submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, `{"method":"password","identifier":"a@example.com"}`)
		assertLimitStoreUnavailable(t, resp, logged)
	})
	t.Run("저장소가 받으면 로그인 제출을 넘긴다", func(t *testing.T) {
		store := &failingStore{fails: func(string) bool { return false }}
		stream := streams(t, &extproc.Server{Courier: &fakeCourier{}, Rules: policy.Rules{Counter: store, Limits: policy.DefaultLimits}})
		resp := submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, `{"method":"password","identifier":"a@example.com"}`)
		require.NotNil(t, resp.GetRequestBody(), "거절함: %v", resp)
	})
}
