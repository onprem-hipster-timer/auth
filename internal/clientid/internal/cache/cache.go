// Package cache는 값마다 정한 시간 동안만 두고 개수에 상한이 있는 메모리 캐시(Cache)와, 1분마다 고르게 채워지는 토큰 버킷(Budget),
// 문서와 키 집합을 새로 가져오는 수를 등록 가능 도메인마다, 그리고 모두 합쳐 세는 Limit이다.
package cache

import (
	"sync"
	"time"
)

// Cache는 키마다 값 하나를 정한 시간 동안 둔다. 값은 New가 정한 개수까지이고, 가득 차면 시간이 지난 값을 버리고, 그래도 가득 차면 가장
// 먼저 버릴 값을 버린다.
type Cache[V any] struct {
	mu      sync.Mutex
	entries map[string]entry[V]
	max     int
	now     func() time.Time
}

// New는 값을 limit개까지 두는 Cache다. now는 현재 시각이다.
func New[V any](limit int, now func() time.Time) *Cache[V] {
	return &Cache[V]{entries: map[string]entry[V]{}, max: limit, now: now}
}

// Get은 key의 값이다. 없거나 시간이 지났으면 ok가 false다.
func (c *Cache[V]) Get(key string) (value V, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return value, false
	}
	if !c.now().Before(e.expires) {
		delete(c.entries, key)
		return value, false
	}
	return e.value, true
}

// Put은 key의 값을 ttl 동안 둔다. ttl이 0 이하이면 두지 않고 key의 값을 버린다.
func (c *Cache[V]) Put(key string, value V, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, key)
	if ttl <= 0 || c.max < 1 {
		return
	}
	now := c.now()
	if len(c.entries) >= c.max {
		c.evict(now)
	}
	c.entries[key] = entry[V]{value: value, expires: now.Add(ttl)}
}

// evict는 시간이 지난 값을 버리고, 그래도 가득 차 있으면 가장 먼저 버릴 값 하나를 버린다.
func (c *Cache[V]) evict(now time.Time) {
	var first string
	for key, e := range c.entries {
		if !now.Before(e.expires) {
			delete(c.entries, key)
		} else if first == "" || e.expires.Before(c.entries[first].expires) {
			first = key
		}
	}
	if len(c.entries) >= c.max {
		delete(c.entries, first)
	}
}
