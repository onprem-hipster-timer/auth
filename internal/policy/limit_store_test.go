package policy

import (
	"testing"
	"time"
)

// record는 s로 key를 SubmitLimit과 SubmitWindow로 한 번 센다.
func record(t *testing.T, s LimitStore, key string) (allowed bool, retryAfter int) {
	t.Helper()
	allowed, retryAfter, err := s.Record(t.Context(), key, SubmitLimit, SubmitWindow)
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

func TestMemoryLimitStoreLimit(t *testing.T) {
	t.Run("같은 키로 60번까지 받고 61번째는 61초 뒤에 다시 하라며 거절한다", func(t *testing.T) {
		s, _ := newTestStore()
		if n := recordTimes(t, s, "k", 60); n != 60 {
			t.Fatalf("받은 수 %d", n)
		}
		if ok, reset := record(t, s, "k"); ok || reset != 61 {
			t.Fatalf("61번째: %v, %d", ok, reset)
		}
	})
	t.Run("처음 받은 제출의 다시 할 때까지 남은 초는 61이다", func(t *testing.T) {
		s, _ := newTestStore()
		if ok, reset := record(t, s, "k"); !ok || reset != 61 {
			t.Fatalf("첫 제출: %v, %d", ok, reset)
		}
	})
	t.Run("60번 받은 뒤 10.5초가 지나 거절하면 남은 49.5초를 버림해 50초 뒤에 다시 하라고 한다", func(t *testing.T) {
		s, c := newTestStore()
		recordTimes(t, s, "k", 60)
		c.t = c.t.Add(10500 * time.Millisecond)
		if ok, reset := record(t, s, "k"); ok || reset != 50 {
			t.Fatalf("거절: %v, %d", ok, reset)
		}
	})
}

func TestMemoryLimitStoreWindow(t *testing.T) {
	t.Run("가장 오래된 제출에서 59.999초가 지나면 거절하고 1초 뒤에 다시 하라고 하며, 60초가 지나면 받는다", func(t *testing.T) {
		s, c := newTestStore()
		start := c.t
		recordTimes(t, s, "k", 60)
		c.t = start.Add(SubmitWindow - time.Millisecond)
		if ok, reset := record(t, s, "k"); ok || reset != 1 {
			t.Fatalf("59.999초: %v, %d", ok, reset)
		}
		c.t = start.Add(SubmitWindow)
		if n := recordTimes(t, s, "k", 61); n != 60 {
			t.Fatalf("60초 뒤 받은 수 %d", n)
		}
	})
	t.Run("거절한 제출은 세지 않아 받은 제출이 창을 벗어나면 다시 60번 받는다", func(t *testing.T) {
		s, c := newTestStore()
		start := c.t
		recordTimes(t, s, "k", 60)
		c.t = start.Add(30 * time.Second)
		if n := recordTimes(t, s, "k", 60); n != 0 {
			t.Fatalf("30초 뒤 받은 수 %d", n)
		}
		c.t = start.Add(SubmitWindow)
		if n := recordTimes(t, s, "k", 60); n != 60 {
			t.Fatalf("60초 뒤 받은 수 %d", n)
		}
	})
	t.Run("창은 미끄러져 30초 간격으로 30번씩 받은 뒤 60초가 지나면 앞의 30번만 빠진다", func(t *testing.T) {
		s, c := newTestStore()
		start := c.t
		recordTimes(t, s, "k", 30)
		c.t = start.Add(30 * time.Second)
		recordTimes(t, s, "k", 30)
		c.t = start.Add(SubmitWindow)
		if n := recordTimes(t, s, "k", 31); n != 30 {
			t.Fatalf("받은 수 %d", n)
		}
	})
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
		c.t = c.t.Add(SubmitWindow)
		record(t, s, "b")
		if _, ok := s.requests["a"]; ok || len(s.requests) != 1 {
			t.Fatalf("남은 키: %v", s.requests)
		}
	})
	t.Run("창이 긴 키는 짧은 창으로 다른 키를 셀 때 지우지 않는다", func(t *testing.T) {
		s, c := newTestStore()
		if _, _, err := s.Record(t.Context(), "long", 1, 2*SubmitWindow); err != nil {
			t.Fatal(err)
		}
		c.t = c.t.Add(SubmitWindow)
		record(t, s, "b")
		if ok, _, _ := s.Record(t.Context(), "long", 1, 2*SubmitWindow); ok {
			t.Fatal("창 안의 제출을 잊고 받음")
		}
	})
}
