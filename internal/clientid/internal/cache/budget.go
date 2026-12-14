package cache

import (
	"sync"
	"time"
)

// Budget은 1분마다 limit개씩 고르게 채워지는 토큰을 limit개까지 모아 두는 버킷이다. 처음에는 가득 차 있다.
type Budget struct {
	mu     sync.Mutex
	tokens float64
	limit  float64
	last   time.Time
	now    func() time.Time
}

// PerMinute는 1분마다 limit개씩 채워지는 Budget이다. now는 현재 시각이다.
func PerMinute(limit int, now func() time.Time) *Budget {
	return &Budget{tokens: float64(limit), limit: float64(limit), last: now(), now: now}
}

// Take는 토큰이 하나 이상 있으면 하나를 쓰고 true다. 없으면 쓰지 않고 false다. 시각이 뒤로 가면 토큰을 채우지 않는다.
func (b *Budget) Take() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if elapsed := now.Sub(b.last); elapsed > 0 {
		b.tokens = min(b.limit, b.tokens+b.limit*elapsed.Minutes())
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Last는 마지막으로 Take를 부른 시각이다. 부른 적이 없으면 만든 시각이다.
func (b *Budget) Last() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.last
}
