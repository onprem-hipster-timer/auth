package ratelimit_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/adapter/ratelimit"
)

// 테스트가 세는 한도와 창 길이.
const (
	testLimit  = 60
	testWindow = 60 * time.Second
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

// record는 s로 키 k를 testLimit과 testWindow로 한 번 센다.
func record(t *testing.T, s ratelimit.Store) (allowed bool, retryAfter int) {
	t.Helper()
	allowed, retryAfter, err := s.Record(t.Context(), "k", testLimit, testWindow)
	require.NoError(t, err)
	return allowed, retryAfter
}

// recordTimes는 키 k로 n번 세고 받은 수를 돌려준다.
func recordTimes(t *testing.T, s ratelimit.Store, n int) int {
	t.Helper()
	allowed := 0
	for range n {
		if ok, _ := record(t, s); ok {
			allowed++
		}
	}
	return allowed
}

func TestMemoryStoreLimit(t *testing.T) {
	t.Run("같은 키로 60번까지 받고 61번째는 61초 뒤에 다시 하라며 거절한다", func(t *testing.T) {
		s, _ := newTestStore()
		require.Equal(t, 60, recordTimes(t, s, 60), "받은 수")
		ok, reset := record(t, s)
		require.False(t, ok, "61번째")
		require.Equal(t, 61, reset, "61번째")
	})
	t.Run("처음 받은 제출의 다시 할 때까지 남은 초는 61이다", func(t *testing.T) {
		s, _ := newTestStore()
		ok, reset := record(t, s)
		require.True(t, ok, "첫 제출")
		require.Equal(t, 61, reset, "첫 제출")
	})
	t.Run("60번 받은 뒤 10.5초가 지나 거절하면 남은 49.5초를 버림해 50초 뒤에 다시 하라고 한다", func(t *testing.T) {
		s, c := newTestStore()
		recordTimes(t, s, 60)
		c.t = c.t.Add(10500 * time.Millisecond)
		ok, reset := record(t, s)
		require.False(t, ok, "거절")
		require.Equal(t, 50, reset, "거절")
	})
}

func TestMemoryStoreWindow(t *testing.T) {
	t.Run("가장 오래된 제출에서 59.999초가 지나면 거절하고 1초 뒤에 다시 하라고 하며, 60초가 지나면 받는다", func(t *testing.T) {
		s, c := newTestStore()
		start := c.t
		recordTimes(t, s, 60)
		c.t = start.Add(testWindow - time.Millisecond)
		ok, reset := record(t, s)
		require.False(t, ok, "59.999초")
		require.Equal(t, 1, reset, "59.999초")
		c.t = start.Add(testWindow)
		require.Equal(t, 60, recordTimes(t, s, 61), "60초 뒤 받은 수")
	})
	t.Run("거절한 제출은 세지 않아 받은 제출이 창을 벗어나면 다시 60번 받는다", func(t *testing.T) {
		s, c := newTestStore()
		start := c.t
		recordTimes(t, s, 60)
		c.t = start.Add(30 * time.Second)
		require.Equal(t, 0, recordTimes(t, s, 60), "30초 뒤 받은 수")
		c.t = start.Add(testWindow)
		require.Equal(t, 60, recordTimes(t, s, 60), "60초 뒤 받은 수")
	})
	t.Run("창은 미끄러져 30초 간격으로 30번씩 받은 뒤 60초가 지나면 앞의 30번만 빠진다", func(t *testing.T) {
		s, c := newTestStore()
		start := c.t
		recordTimes(t, s, 30)
		c.t = start.Add(30 * time.Second)
		recordTimes(t, s, 30)
		c.t = start.Add(testWindow)
		require.Equal(t, 30, recordTimes(t, s, 31), "받은 수")
	})
}

func TestMemoryStoreContract(t *testing.T) {
	testStoreContract(t, func(*testing.T) (ratelimit.Store, func(time.Duration)) {
		s, c := newTestStore()
		return s, func(d time.Duration) { c.t = c.t.Add(d) }
	})
}

// contractWindow는 testStoreContract가 쓰는 창 길이다.
const contractWindow = 2 * time.Second

// testStoreContract는 newStore가 만든 Store가 Store.Record의 약속을 지키는지 본다. newStore는 비어 있는
// 저장소와, 저장소가 보는 시각을 d만큼 옮기는 함수를 돌려준다. Store 구현마다 이 함수로 테스트를 하나 둔다.
func testStoreContract(t *testing.T, newStore func(t *testing.T) (ratelimit.Store, func(d time.Duration))) {
	t.Helper()
	hit := func(t *testing.T, s ratelimit.Store, key string, limit int) (bool, int) {
		t.Helper()
		allowed, retryAfter, err := s.Record(t.Context(), key, limit, contractWindow)
		require.NoError(t, err)
		return allowed, retryAfter
	}
	t.Run("한도만큼 받고 그다음은 창 길이에 1초를 더한 값 안에서 다시 하라며 거절한다", func(t *testing.T) {
		s, _ := newStore(t)
		for i := range 3 {
			ok, retryAfter := hit(t, s, "k", 3)
			require.True(t, ok, "%d번째", i+1)
			require.GreaterOrEqual(t, retryAfter, 1, "%d번째", i+1)
			require.LessOrEqual(t, retryAfter, 3, "%d번째", i+1)
		}
		ok, retryAfter := hit(t, s, "k", 3)
		require.False(t, ok, "4번째")
		require.GreaterOrEqual(t, retryAfter, 1, "4번째")
		require.LessOrEqual(t, retryAfter, 3, "4번째")
	})
	t.Run("키마다 따로 센다", func(t *testing.T) {
		s, _ := newStore(t)
		hit(t, s, "a", 1)
		ok, _ := hit(t, s, "b", 1)
		require.True(t, ok, "다른 키를 거절함")
		ok, _ = hit(t, s, "a", 1)
		require.False(t, ok, "한도를 넘은 키를 받음")
	})
	t.Run("거절한 제출은 세지 않아 받은 제출이 창을 벗어나면 다시 한도만큼 받는다", func(t *testing.T) {
		s, advance := newStore(t)
		hit(t, s, "k", 2)
		hit(t, s, "k", 2)
		advance(contractWindow / 2)
		for range 3 {
			ok, _ := hit(t, s, "k", 2)
			require.False(t, ok, "창 안에서 한도를 넘어 받음")
		}
		advance(contractWindow/2 + 100*time.Millisecond)
		for i := range 2 {
			ok, _ := hit(t, s, "k", 2)
			require.True(t, ok, "창이 지난 뒤 %d번째를 거절함", i+1)
		}
	})
	t.Run("같은 키로 함께 세어도 한도만큼만 받는다", func(t *testing.T) {
		s, _ := newStore(t)
		assertConcurrentLimit(t, s, 100, 10)
	})
}

// assertConcurrentLimit은 goroutine n개가 같은 키로 한 번씩 함께 셀 때 limit번만 받는지 본다.
func assertConcurrentLimit(t *testing.T, s ratelimit.Store, n, limit int) {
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
	require.Empty(t, failures)
	require.Equal(t, limit, allowed, "받은 수")
}
