// Package ratelimit은 요청 한도가 세는 제출을 키마다 기록하는 저장소다. 몇 번까지 받을지와 무엇을 키로 셀지는 정하지 않는다
// (internal/policy).
package ratelimit

import (
	"context"
	"sync"
	"time"
)

// docs:limit-store:start

// Store는 요청 한도가 세는 값을 두는 곳이다. policy 서비스의 요청 제한 규칙은 이 약속을 지키는 저장소로만 센다.
type Store interface {
	// Record는 key로 제출 하나를 센다. 지난 window 안에 받은 제출이 limit번보다 적으면 받고(allowed가 true) 세며,
	// 아니면 거절하고 세지 않는다. 같은 key로 함께 불러도 창 안에서 limit번보다 많이 받지 않는다.
	// retryAfter는 창 안의 가장 오래된 받은 제출이 창을 벗어날 때까지 남은 초를 버림해 1을 더한 값이다.
	// limit은 1 이상이다. 세는 값을 읽거나 쓸 수 없으면 err를 돌려준다.
	Record(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, retryAfter int, err error)
}

// docs:limit-store:end

// MemoryStore는 세는 값을 프로세스 메모리에 두는 Store다. 오류를 돌려주지 않는다.
type MemoryStore struct {
	mu       sync.Mutex
	now      func() time.Time
	requests map[string]memoryRecord
	swept    time.Time
}

// memoryRecord는 키 하나의 받은 제출 시각(오래된 것부터)과 그 키를 센 창 길이다.
type memoryRecord struct {
	times  []time.Time
	window time.Duration
}

// MemoryStoreOption은 NewMemoryStore가 만드는 MemoryStore의 설정 하나다.
type MemoryStoreOption func(*MemoryStore)

// WithClock은 MemoryStore가 제출 시각과 창을 셀 때 쓰는 현재 시각을 now로 읽게 한다. 이 옵션이 없으면 time.Now를 쓴다.
func WithClock(now func() time.Time) MemoryStoreOption {
	return func(s *MemoryStore) { s.now = now }
}

// NewMemoryStore는 기록이 비어 있는 MemoryStore다. opts를 차례로 적용한다.
func NewMemoryStore(opts ...MemoryStoreOption) *MemoryStore {
	s := &MemoryStore{now: time.Now, requests: map[string]memoryRecord{}}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Record는 Store.Record다. 마지막으로 지운 뒤 window만큼 지났으면 창을 벗어난 키를 지운다.
func (s *MemoryStore) Record(
	_ context.Context, key string, limit int, window time.Duration,
) (allowed bool, retryAfter int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if now.Sub(s.swept) >= window {
		for k, r := range s.requests {
			if !inWindow(r.times[len(r.times)-1], now, r.window) {
				delete(s.requests, k)
			}
		}
		s.swept = now
	}
	times := s.requests[key].times
	for len(times) > 0 && !inWindow(times[0], now, window) {
		times = times[1:]
	}
	allowed = len(times) < limit
	if allowed {
		times = append(times, now)
	}
	s.requests[key] = memoryRecord{times: times, window: window}
	return allowed, max(1, int(times[0].Add(window).Sub(now).Seconds())+1), nil
}

func inWindow(t, now time.Time, window time.Duration) bool {
	return t.After(now.Add(-window))
}
