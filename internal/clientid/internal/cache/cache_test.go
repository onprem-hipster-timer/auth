package cache_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
)

// clock은 테스트가 움직이는 시각이다.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newCache(limit int) (*cache.Cache[string], *clock) {
	c := &clock{t: time.Unix(1000, 0)}
	return cache.New[string](limit, c.now), c
}

func TestCache(t *testing.T) {
	t.Run("둔 값은 정한 시간 동안만 읽힌다", func(t *testing.T) {
		c, clk := newCache(4)
		c.Put("a", "1", time.Minute)
		got, ok := c.Get("a")
		assert.True(t, ok)
		assert.Equal(t, "1", got)
		clk.t = clk.t.Add(time.Minute - time.Nanosecond)
		_, ok = c.Get("a")
		assert.True(t, ok)
		clk.t = clk.t.Add(time.Nanosecond)
		_, ok = c.Get("a")
		assert.False(t, ok)
	})
	t.Run("시간이 0 이하이면 두지 않고 있던 값도 버린다", func(t *testing.T) {
		c, _ := newCache(4)
		c.Put("a", "1", time.Minute)
		c.Put("a", "2", 0)
		_, ok := c.Get("a")
		assert.False(t, ok)
		c.Put("b", "1", -time.Second)
		_, ok = c.Get("b")
		assert.False(t, ok)
	})
	t.Run("같은 키에 다시 두면 새 값과 새 시간이다", func(t *testing.T) {
		c, clk := newCache(4)
		c.Put("a", "1", time.Minute)
		c.Put("a", "2", 2*time.Minute)
		clk.t = clk.t.Add(90 * time.Second)
		got, ok := c.Get("a")
		assert.True(t, ok)
		assert.Equal(t, "2", got)
	})
	t.Run("없는 키는 읽히지 않는다", func(t *testing.T) {
		c, _ := newCache(4)
		_, ok := c.Get("x")
		assert.False(t, ok)
	})
}

func TestCacheLimit(t *testing.T) {
	t.Run("가득 차면 시간이 지난 값부터 버린다", func(t *testing.T) {
		c, clk := newCache(2)
		c.Put("old", "1", time.Second)
		c.Put("keep", "2", time.Hour)
		clk.t = clk.t.Add(2 * time.Second)
		c.Put("new", "3", time.Minute)
		_, keep := c.Get("keep")
		_, added := c.Get("new")
		assert.True(t, keep)
		assert.True(t, added)
	})
	t.Run("가득 차고 시간이 지난 값이 없으면 가장 먼저 버릴 값을 버린다", func(t *testing.T) {
		c, _ := newCache(2)
		c.Put("soon", "1", time.Minute)
		c.Put("late", "2", time.Hour)
		c.Put("new", "3", 30*time.Minute)
		_, soon := c.Get("soon")
		_, late := c.Get("late")
		_, added := c.Get("new")
		assert.False(t, soon)
		assert.True(t, late)
		assert.True(t, added)
	})
	t.Run("값은 상한 개수를 넘지 않는다", func(t *testing.T) {
		c, _ := newCache(3)
		for _, k := range []string{"a", "b", "c", "d", "e"} {
			c.Put(k, k, time.Hour)
		}
		kept := 0
		for _, k := range []string{"a", "b", "c", "d", "e"} {
			if _, ok := c.Get(k); ok {
				kept++
			}
		}
		assert.Equal(t, 3, kept)
	})
}
