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

func assertRateLimited(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	require.Equal(t, 429, int(immediate.GetStatus().GetCode()), "429로 답하지 않음: %v", resp)
	want := `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":61}`
	require.Equal(t, want, string(immediate.GetBody()))
	got := map[string]string{}
	for _, h := range immediate.GetHeaders().GetSetHeaders() {
		got[h.GetHeader().GetKey()] = string(h.GetHeader().GetRawValue())
	}
	wantHeaders := map[string]string{
		"content-type": "application/json", "retry-after": "61", "x-ratelimit-limit": "60",
		"x-ratelimit-remaining": "0", "x-ratelimit-reset": "61",
	}
	require.Len(t, got, len(wantHeaders), "헤더 %v", got)
	for k, v := range wantHeaders {
		require.Equal(t, v, got[k], "헤더 %v", got)
	}
}

func requestHeadersFrom(method, path, address string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers: headerMap(":method", method, ":path", path), EndOfStream: true,
		}},
		Attributes: sourceAddress(address),
	}
}

// exhaust는 ip로 POST /self-service/login/api를 60번 보내 한도를 채운다.
func exhaust(t *testing.T, stream func() extprocv3.ExternalProcessor_ProcessClient, ip string) {
	t.Helper()
	for i := range 60 {
		resp := exchange(t, stream(), fromIP("POST", "/identity/self-service/login/api", "", ip, true))
		require.NotNil(t, resp.GetRequestHeaders(), "%d번째 제출을 거절함: %v", i+1, resp)
	}
}

// newLimitedServer는 testClientIPHeader로 클라이언트 주소를 읽고 제출을 세는 Server다.
func newLimitedServer() *extproc.Server {
	l, _ := newTestLimiter()
	return &extproc.Server{Courier: &fakeCourier{}, Rules: *l, ClientIPHeader: testClientIPHeader}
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
