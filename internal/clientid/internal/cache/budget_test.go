package cache_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
)

// drain은 b의 토큰을 다 쓰고 쓴 개수를 돌려준다.
func drain(b *cache.Budget) int {
	taken := 0
	for b.Take() {
		taken++
	}
	return taken
}

func TestBudget(t *testing.T) {
	t.Run("처음에는 상한만큼 받고 그다음은 받지 않는다", func(t *testing.T) {
		b := cache.PerMinute(60, (&clock{time.Unix(1000, 0)}).now)
		for i := range 60 {
			require.True(t, b.Take(), "%d번째", i+1)
		}
		assert.False(t, b.Take())
		assert.False(t, b.Take())
	})
	t.Run("다 쓴 뒤에는 1초마다 하나씩 다시 받는다", func(t *testing.T) {
		c := &clock{time.Unix(1000, 0)}
		b := cache.PerMinute(60, c.now)
		drain(b)
		c.t = c.t.Add(999 * time.Millisecond)
		assert.False(t, b.Take())
		c.t = c.t.Add(time.Millisecond)
		assert.True(t, b.Take())
		assert.False(t, b.Take())
	})
	t.Run("오래 쉬어도 상한보다 많이 모으지 않는다", func(t *testing.T) {
		c := &clock{time.Unix(1000, 0)}
		b := cache.PerMinute(60, c.now)
		c.t = c.t.Add(time.Hour)
		assert.Equal(t, 60, drain(b))
	})
	t.Run("시각이 뒤로 가도 토큰을 더하지 않는다", func(t *testing.T) {
		c := &clock{time.Unix(1000, 0)}
		b := cache.PerMinute(2, c.now)
		drain(b)
		c.t = c.t.Add(-time.Hour)
		assert.False(t, b.Take())
		c.t = c.t.Add(30 * time.Second)
		assert.True(t, b.Take(), "뒤로 간 시각에서 30초 지나면 하나를 다시 받는다")
	})
	t.Run("상한이 0이면 받지 않는다", func(t *testing.T) {
		assert.False(t, cache.PerMinute(0, time.Now).Take())
	})
}
