package oauthflow

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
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
