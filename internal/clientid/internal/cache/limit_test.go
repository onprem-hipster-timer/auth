package cache_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
)

func doc(host string) string { return "https://" + host + "/oauth/client.json" }

func TestTakePerDomain(t *testing.T) {
	t.Run("하위 도메인이 달라도 등록 가능 도메인이 같으면 함께 세고 다른 도메인은 따로 센다", func(t *testing.T) {
		l := cache.NewLimit(100, 3, 10, (&clock{time.Unix(1000, 0)}).now)
		for _, host := range []string{"example.com", "a.example.com", "b.c.example.com"} {
			require.NoError(t, l.Take(doc(host), true), host)
		}
		assert.ErrorIs(t, l.Take(doc("d.example.com"), true), cache.ErrLimit)
		assert.NoError(t, l.Take(doc("a.example.org"), true))
	})
	t.Run("공개 접미사 아래의 등록 가능 도메인으로 센다", func(t *testing.T) {
		l := cache.NewLimit(100, 1, 10, (&clock{time.Unix(1000, 0)}).now)
		require.NoError(t, l.Take(doc("a.example.co.uk"), true))
		assert.ErrorIs(t, l.Take(doc("b.example.co.uk"), true), cache.ErrLimit)
		assert.NoError(t, l.Take(doc("a.other.co.uk"), true))
		require.NoError(t, l.Take(doc("one.github.io"), true))
		assert.NoError(t, l.Take(doc("two.github.io"), true))
	})
	t.Run("포트와 호스트의 대소문자가 달라도 등록 가능 도메인이 같으면 함께 센다", func(t *testing.T) {
		l := cache.NewLimit(100, 2, 10, (&clock{time.Unix(1000, 0)}).now)
		require.NoError(t, l.Take(doc("a.example.com:8443"), true))
		require.NoError(t, l.Take(doc("A.Example.COM"), true))
		assert.ErrorIs(t, l.Take(doc("a.example.com"), true), cache.ErrLimit)
	})
	t.Run("도메인의 상한에 닿은 요청은 모두 합친 수를 쓰지 않는다", func(t *testing.T) {
		l := cache.NewLimit(2, 1, 10, (&clock{time.Unix(1000, 0)}).now)
		require.NoError(t, l.Take(doc("a.example.com"), true))
		for range 5 {
			assert.ErrorIs(t, l.Take(doc("b.example.com"), true), cache.ErrLimit)
		}
		require.NoError(t, l.Take(doc("a.example.org"), true))
		assert.ErrorIs(t, l.Take(doc("a.example.net"), true), cache.ErrLimit)
	})
	t.Run("다 쓴 도메인은 1분에 상한만큼 고르게 다시 채워 받는다", func(t *testing.T) {
		c := &clock{time.Unix(1000, 0)}
		l := cache.NewLimit(100, 6, 10, c.now)
		for i := range 6 {
			require.NoError(t, l.Take(doc(fmt.Sprintf("s%d.example.com", i)), true))
		}
		c.t = c.t.Add(9 * time.Second)
		assert.ErrorIs(t, l.Take(doc("x.example.com"), true), cache.ErrLimit)
		c.t = c.t.Add(2 * time.Second)
		assert.NoError(t, l.Take(doc("y.example.com"), true))
		assert.ErrorIs(t, l.Take(doc("z.example.com"), true), cache.ErrLimit)
	})
}

func TestTakeNoDomain(t *testing.T) {
	for _, host := range []string{"co.uk", "github.io", "com"} {
		t.Run(host+"처럼 호스트가 공개 접미사 자체이면 아무것도 쓰지 않고 등록 가능 도메인이 없다는 오류다", func(t *testing.T) {
			l := cache.NewLimit(1, 1, 10, (&clock{time.Unix(1000, 0)}).now)
			assert.ErrorIs(t, l.Take(doc(host), true), cache.ErrNoDomain)
			assert.NoError(t, l.Take(doc("client.example.com"), true))
		})
	}
}

func TestTakeTrackedDomains(t *testing.T) {
	t.Run("세는 도메인이 가득 차면 가장 오래전에 쓴 도메인을 버리고 그 도메인은 가득 찬 채로 다시 센다", func(t *testing.T) {
		c := &clock{time.Unix(1000, 0)}
		l := cache.NewLimit(100, 1, 2, c.now)
		require.NoError(t, l.Take(doc("a.example.com"), true))
		c.t = c.t.Add(time.Second)
		require.NoError(t, l.Take(doc("a.example.org"), true))
		c.t = c.t.Add(time.Second)
		require.NoError(t, l.Take(doc("a.example.net"), true))
		assert.ErrorIs(t, l.Take(doc("b.example.org"), true), cache.ErrLimit)
		assert.ErrorIs(t, l.Take(doc("b.example.net"), true), cache.ErrLimit)
		assert.NoError(t, l.Take(doc("b.example.com"), true))
	})
	t.Run("1분 넘게 쓰지 않은 도메인은 가장 오래전에 쓴 도메인보다 먼저 모두 버린다", func(t *testing.T) {
		c := &clock{time.Unix(1000, 0)}
		l := cache.NewLimit(100, 1, 3, c.now)
		require.NoError(t, l.Take(doc("a.example.com"), true))
		require.NoError(t, l.Take(doc("a.example.org"), true))
		c.t = c.t.Add(time.Minute)
		require.NoError(t, l.Take(doc("a.example.net"), true))
		c.t = c.t.Add(time.Second)
		require.NoError(t, l.Take(doc("a.example.edu"), true))
		require.NoError(t, l.Take(doc("a.example.info"), true))
		assert.ErrorIs(t, l.Take(doc("b.example.net"), true), cache.ErrLimit)
		assert.ErrorIs(t, l.Take(doc("b.example.edu"), true), cache.ErrLimit)
	})
}

func TestTakeWithoutTotal(t *testing.T) {
	t.Run("모두 합친 상한에 닿았어도 도메인에서만 쓰고 받으며 모두 합친 수는 쓰지 않는다", func(t *testing.T) {
		l := cache.NewLimit(1, 2, 10, (&clock{time.Unix(1000, 0)}).now)
		require.NoError(t, l.Take(doc("a.example.com"), true))
		require.ErrorIs(t, l.Take(doc("a.example.org"), true), cache.ErrLimit)
		require.NoError(t, l.Take(doc("a.example.net"), false))
		require.NoError(t, l.Take(doc("b.example.net"), false))
		assert.ErrorIs(t, l.Take(doc("b.example.org"), true), cache.ErrLimit)
	})
	t.Run("도메인의 상한은 그대로 센다", func(t *testing.T) {
		l := cache.NewLimit(100, 1, 10, (&clock{time.Unix(1000, 0)}).now)
		require.NoError(t, l.Take(doc("a.example.com"), false))
		assert.ErrorIs(t, l.Take(doc("b.example.com"), false), cache.ErrLimit)
		assert.ErrorIs(t, l.Take(doc("c.example.com"), true), cache.ErrLimit)
	})
	t.Run("등록 가능 도메인을 정할 수 없는 주소는 받지 않는다", func(t *testing.T) {
		l := cache.NewLimit(100, 1, 10, (&clock{time.Unix(1000, 0)}).now)
		assert.ErrorIs(t, l.Take(doc("co.uk"), false), cache.ErrNoDomain)
	})
}
