package policytest

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// failingStore는 fails가 참인 키에 오류를 돌려주고, 아니면 받는 LimitStore다.
type failingStore struct {
	fails func(key string) bool
	calls int
}

func (s *failingStore) Record(_ context.Context, key string, _ int, _ time.Duration) (bool, int, error) {
	s.calls++
	if s.fails(key) {
		return false, 0, errors.New("저장소에 닿지 않음")
	}
	return true, 1, nil
}

// captureLog는 테스트가 끝날 때까지 log의 출력을 모아 돌려준다.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &buf
}

func assertLimitStoreUnavailable(t *testing.T, resp *extprocv3.ProcessingResponse, logged *bytes.Buffer) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != 502 || string(immediate.GetBody()) != `{"detail":"Authentication service unavailable"}` {
		t.Fatalf("502로 답하지 않음: %v", resp)
	}
	if n := strings.Count(logged.String(), "요청 한도 저장소를 쓸 수 없음"); n != 1 {
		t.Fatalf("로그 %d줄: %q", n, logged.String())
	}
}

func TestProcessLimitStoreError(t *testing.T) {
	t.Run("저장소가 오류를 돌려주면 POST를 Kratos로 넘기지 않고 502로 답하며 로그를 한 줄 남긴다", func(t *testing.T) {
		store := &failingStore{fails: func(string) bool { return true }}
		stream := streams(t, &policy.Server{Courier: &fakeCourier{}, Limiter: policy.NewSubmitLimiter(store, policy.DefaultLimits)})
		logged := captureLog(t)
		assertLimitStoreUnavailable(t, exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1")), logged)
		if store.calls != 1 {
			t.Fatalf("저장소를 %d번 부름", store.calls)
		}
	})
	t.Run("식별자를 셀 때 저장소가 오류를 돌려주면 로그인 제출을 본문을 받은 뒤 502로 답하며 로그를 한 줄 남긴다", func(t *testing.T) {
		store := &failingStore{fails: func(key string) bool { return strings.Contains(key, " identifier ") }}
		stream := streams(t, &policy.Server{Courier: &fakeCourier{}, Limiter: policy.NewSubmitLimiter(store, policy.DefaultLimits)})
		logged := captureLog(t)
		resp := submitBody(t, stream(), "POST", "/identity/self-service/login?flow=a", jsonType, `{"method":"password","identifier":"a@example.com"}`)
		assertLimitStoreUnavailable(t, resp, logged)
	})
	t.Run("저장소가 받으면 제출을 넘긴다", func(t *testing.T) {
		store := &failingStore{fails: func(string) bool { return false }}
		stream := streams(t, &policy.Server{Courier: &fakeCourier{}, Limiter: policy.NewSubmitLimiter(store, policy.DefaultLimits)})
		if resp := exchange(t, stream(), fromIP("POST", "/identity/x", "", "203.0.113.1")); resp.GetRequestHeaders() == nil {
			t.Fatalf("거절함: %v", resp)
		}
	})
}
