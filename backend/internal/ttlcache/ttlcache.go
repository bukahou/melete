// Package ttlcache 是进程内的短时缓存：记几秒，省掉同一件事的反复查询。
//
// 只用在「晚几秒知道也行」的判断上；条目有上限，不会被大量不同的键撑大。
package ttlcache

import (
	"sync"
	"time"
)

type entry[V any] struct {
	value   V
	expires time.Time
}

// Cache 可以并发使用。
type Cache[K comparable, V any] struct {
	ttl   time.Duration
	limit int
	now   func() time.Time

	mu      sync.Mutex
	entries map[K]entry[V]
	// generation 每次 Clear 加一：查询途中清过的，查到的旧结果不再存进来
	generation uint64
}

// New 每条记 ttl 这么久，最多 limit 条。
func New[K comparable, V any](ttl time.Duration, limit int, now func() time.Time) *Cache[K, V] {
	return &Cache[K, V]{ttl: ttl, limit: limit, now: now, entries: make(map[K]entry[V])}
}

// Load 有没过期的就用，没有就调 load 去查并记下。查询出错时不记，原样返回。
func (c *Cache[K, V]) Load(key K, load func() (V, error)) (V, error) {
	c.mu.Lock()
	found, ok := c.entries[key]
	generation := c.generation
	c.mu.Unlock()
	if ok && c.now().Before(found.expires) {
		return found.value, nil
	}
	value, err := load()
	if err != nil {
		return value, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation == c.generation {
		c.makeRoom()
		c.entries[key] = entry[V]{value: value, expires: c.now().Add(c.ttl)}
	}
	return value, nil
}

// makeRoom 满了先清过期的；都没过期就全部清掉（下一次重查，不影响对错）。调用方持锁。
func (c *Cache[K, V]) makeRoom() {
	if len(c.entries) < c.limit {
		return
	}
	now := c.now()
	for key, e := range c.entries {
		if !now.Before(e.expires) {
			delete(c.entries, key)
		}
	}
	if len(c.entries) >= c.limit {
		clear(c.entries)
	}
}

// Clear 全部忘掉。
func (c *Cache[K, V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
	c.generation++
}
