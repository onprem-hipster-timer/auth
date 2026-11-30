package policy

import (
	"testing"
	"time"
)

// clock은 테스트가 옮기는 시계다.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// newTestStore는 시계를 c로 둔 MemoryLimitStore다.
func newTestStore() (*MemoryLimitStore, *clock) {
	c := &clock{t: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
	s := NewMemoryLimitStore(WithClock(c.now))
	return s, c
}

// record는 s로 key를 SubmitLimit과 SubmitWindow로 한 번 센다.
func record(t *testing.T, s LimitStore, key string) (allowed bool, retryAfter int) {
	t.Helper()
	allowed, retryAfter, err := s.Record(t.Context(), key, DefaultLimits.PerIP, DefaultLimits.Window)
	if err != nil {
		t.Fatal(err)
	}
	return allowed, retryAfter
}

// recordTimes는 key로 n번 세고 받은 수를 돌려준다.
func recordTimes(t *testing.T, s LimitStore, key string, n int) int {
	t.Helper()
	allowed := 0
	for range n {
		if ok, _ := record(t, s, key); ok {
			allowed++
		}
	}
	return allowed
}

func TestMemoryLimitStoreKeys(t *testing.T) {
	t.Run("한 키가 한도에 닿아도 다른 키는 받는다", func(t *testing.T) {
		s, _ := newTestStore()
		recordTimes(t, s, "a", 61)
		if ok, _ := record(t, s, "b"); !ok {
			t.Fatal("다른 키를 거절함")
		}
	})
	t.Run("창을 벗어난 키는 창 길이만큼 지난 뒤 다른 키를 셀 때 지운다", func(t *testing.T) {
		s, c := newTestStore()
		record(t, s, "a")
		c.t = c.t.Add(DefaultLimits.Window)
		record(t, s, "b")
		if _, ok := s.requests["a"]; ok || len(s.requests) != 1 {
			t.Fatalf("남은 키: %v", s.requests)
		}
	})
	t.Run("창이 긴 키는 짧은 창으로 다른 키를 셀 때 지우지 않는다", func(t *testing.T) {
		s, c := newTestStore()
		if _, _, err := s.Record(t.Context(), "long", 1, 2*DefaultLimits.Window); err != nil {
			t.Fatal(err)
		}
		c.t = c.t.Add(DefaultLimits.Window)
		record(t, s, "b")
		if ok, _, _ := s.Record(t.Context(), "long", 1, 2*DefaultLimits.Window); ok {
			t.Fatal("창 안의 제출을 잊고 받음")
		}
	})
}
