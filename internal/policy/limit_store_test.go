package policy

import (
	"sync"
	"testing"
	"time"
)

// clock은 테스트가 옮기는 시계다.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// newTestStore는 시계를 c로 둔 MemoryLimitStore다.
func newTestStore() (*MemoryLimitStore, *clock) {
	c := &clock{t: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)}
	s := NewMemoryLimitStore()
	s.now = c.now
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
		c.t = start.Add(DefaultLimits.Window - time.Millisecond)
		if ok, reset := record(t, s, "k"); ok || reset != 1 {
			t.Fatalf("59.999초: %v, %d", ok, reset)
		}
		c.t = start.Add(DefaultLimits.Window)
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
		c.t = start.Add(DefaultLimits.Window)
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
		c.t = start.Add(DefaultLimits.Window)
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

func TestMemoryLimitStoreContract(t *testing.T) {
	testLimitStoreContract(t, func(*testing.T) (LimitStore, func(time.Duration)) {
		s, c := newTestStore()
		return s, func(d time.Duration) { c.t = c.t.Add(d) }
	})
}

// contractWindow는 testLimitStoreContract가 쓰는 창 길이다.
const contractWindow = 2 * time.Second

// testLimitStoreContract는 newStore가 만든 LimitStore가 LimitStore.Record의 약속을 지키는지 본다. newStore는 비어 있는
// 저장소와, 저장소가 보는 시각을 d만큼 옮기는 함수를 돌려준다. LimitStore 구현마다 이 함수로 테스트를 하나 둔다.
func testLimitStoreContract(t *testing.T, newStore func(t *testing.T) (LimitStore, func(d time.Duration))) {
	t.Helper()
	hit := func(t *testing.T, s LimitStore, key string, limit int) (bool, int) {
		t.Helper()
		allowed, retryAfter, err := s.Record(t.Context(), key, limit, contractWindow)
		if err != nil {
			t.Fatal(err)
		}
		return allowed, retryAfter
	}
	t.Run("한도만큼 받고 그다음은 창 길이에 1초를 더한 값 안에서 다시 하라며 거절한다", func(t *testing.T) {
		s, _ := newStore(t)
		for i := range 3 {
			if ok, retryAfter := hit(t, s, "k", 3); !ok || retryAfter < 1 || retryAfter > 3 {
				t.Fatalf("%d번째: %v, %d", i+1, ok, retryAfter)
			}
		}
		if ok, retryAfter := hit(t, s, "k", 3); ok || retryAfter < 1 || retryAfter > 3 {
			t.Fatalf("4번째: %v, %d", ok, retryAfter)
		}
	})
	t.Run("키마다 따로 센다", func(t *testing.T) {
		s, _ := newStore(t)
		hit(t, s, "a", 1)
		if ok, _ := hit(t, s, "b", 1); !ok {
			t.Fatal("다른 키를 거절함")
		}
		if ok, _ := hit(t, s, "a", 1); ok {
			t.Fatal("한도를 넘은 키를 받음")
		}
	})
	t.Run("거절한 제출은 세지 않아 받은 제출이 창을 벗어나면 다시 한도만큼 받는다", func(t *testing.T) {
		s, advance := newStore(t)
		hit(t, s, "k", 2)
		hit(t, s, "k", 2)
		advance(contractWindow / 2)
		for range 3 {
			if ok, _ := hit(t, s, "k", 2); ok {
				t.Fatal("창 안에서 한도를 넘어 받음")
			}
		}
		advance(contractWindow/2 + 100*time.Millisecond)
		for i := range 2 {
			if ok, _ := hit(t, s, "k", 2); !ok {
				t.Fatalf("창이 지난 뒤 %d번째를 거절함", i+1)
			}
		}
	})
	t.Run("같은 키로 함께 세어도 한도만큼만 받는다", func(t *testing.T) {
		s, _ := newStore(t)
		assertConcurrentLimit(t, s, 100, 10)
	})
}

// assertConcurrentLimit은 goroutine n개가 같은 키로 한 번씩 함께 셀 때 limit번만 받는지 본다.
func assertConcurrentLimit(t *testing.T, s LimitStore, n, limit int) {
	t.Helper()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		allowed  int
		failures []error
	)
	for range n {
		wg.Go(func() {
			ok, _, err := s.Record(t.Context(), "k", limit, contractWindow)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, err)
			}
			if ok {
				allowed++
			}
		})
	}
	wg.Wait()
	if len(failures) > 0 || allowed != limit {
		t.Fatalf("받은 수 %d, 오류 %v", allowed, failures)
	}
}
