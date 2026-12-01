package extproctest

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/ratelimit"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// clock은 테스트가 옮기는 시계다.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// newTestStore는 시계를 c로 둔 MemoryStore다.
func newTestStore() (*ratelimit.MemoryStore, *clock) {
	c := &clock{t: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
	s := ratelimit.NewMemoryStore(ratelimit.WithClock(c.now))
	return s, c
}

// newTestLimiter는 newTestStore로 DefaultLimits만큼 세는 Rules다.
func newTestLimiter() (*policy.Rules, *clock) {
	s, c := newTestStore()
	return &policy.Rules{Counter: s, Limits: policy.DefaultLimits}, c
}

// newLimitedServer는 source.address로 제출을 세는 Server다.
func newLimitedServer() *extproc.Server {
	l, _ := newTestLimiter()
	return &extproc.Server{Courier: &fakeCourier{}, Rules: *l}
}

// failingStore는 fails가 참인 키에 오류를 돌려주고, 아니면 받는 Counter다.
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
	require.Equal(t, 502, int(immediate.GetStatus().GetCode()), "502로 답하지 않음: %v", resp)
	require.Equal(t, `{"detail":"Authentication service unavailable"}`, string(immediate.GetBody()))
	require.Equal(t, 1, strings.Count(logged.String(), "요청 한도 저장소를 쓸 수 없음"), "로그 %q", logged.String())
}
