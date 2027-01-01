package oauthflow

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/cache"
)

func TestCacheAge(t *testing.T) {
	for _, tc := range []struct {
		name         string
		maxAge, want time.Duration
	}{
		{"max-age가 없는 문서(0)는 하한만큼 쓴다", 0, MinCacheAge},
		{"하한보다 짧은 max-age는 하한만큼 쓴다", 30 * time.Second, MinCacheAge},
		{"하한과 상한 사이의 max-age는 그대로 쓴다", 5 * time.Minute, 5 * time.Minute},
		{"하한과 같은 max-age는 그대로 쓴다", MinCacheAge, MinCacheAge},
		{"상한과 같은 max-age는 그대로 쓴다", MaxCacheAge, MaxCacheAge},
		{"상한보다 긴 max-age는 상한만큼 쓴다", 24 * time.Hour, MaxCacheAge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, cacheAge(tc.maxAge))
		})
	}
}

func TestRefreshFailureAge(t *testing.T) {
	const id = "https://client.example.com/oauth/client.json"
	var lookups atomic.Int64
	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		lookups.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(admin.Close)
	now := time.Unix(1000, 0)
	s := New(clientid.Listener(), admin.URL, clientconfig.Default())
	s.failed = cache.New[fallback](MaxCachedClients, func() time.Time { return now })

	t.Run("Hydra에 없던 클라이언트는 FailureAge가 지나기 전에는 다시 묻지 않는다", func(t *testing.T) {
		assert.NoError(t, s.refresh(t.Context(), id))
		now = now.Add(FailureAge - time.Nanosecond)
		assert.NoError(t, s.refresh(t.Context(), id))
		assert.EqualValues(t, 1, lookups.Load())
	})
	t.Run("Hydra에 없던 클라이언트도 FailureAge가 지나면 다시 묻는다", func(t *testing.T) {
		now = now.Add(time.Nanosecond)
		assert.NoError(t, s.refresh(t.Context(), id))
		assert.EqualValues(t, 2, lookups.Load())
	})
}
