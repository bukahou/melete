// Package ttlcache 是进程内的短时缓存：记几秒，省掉同一件事的反复查询。
//
// 只用在「晚几秒知道也行」的判断上；条目有上限，不会被大量不同的键撑大。
package ttlcache

import (
	"context"
	"sync"
	"time"
)

type entry[V any] struct {
	value   V
	expires time.Time
}

// query 一次正在进行的查询。done 关掉之后，其余的才能读。
type query[V any] struct {
	done  chan struct{}
	value V
	err   error
	// settled 查出了结果，或真的查失败了。false = 查的那个请求自己到了时限（或 panic），等着的要自己再查
	settled bool
}

// Cache 可以并发使用。
type Cache[K comparable, V any] struct {
	ttl   time.Duration
	limit int
	now   func() time.Time

	mu      sync.Mutex
	entries map[K]entry[V]
	// running 每个键正在进行的那一次查询
	running map[K]*query[V]
}

// New 每条记 ttl 这么久，最多 limit 条。
func New[K comparable, V any](ttl time.Duration, limit int, now func() time.Time) *Cache[K, V] {
	return &Cache[K, V]{ttl: ttl, limit: limit, now: now, entries: make(map[K]entry[V]), running: make(map[K]*query[V])}
}

// Load 有没过期的就用，没有就调 load 去查并记下。查询出错时不记，原样返回。
//
// 同一个键同时只查一次，其余的等它的结果。每个调用方只守自己的 ctx：被取消的立刻走；查的那个被取消时，查询照样做完
// （不超过它的时限），不连累等着的；它到了时限还没查成，等着的用自己剩下的时间再查。
func (c *Cache[K, V]) Load(ctx context.Context, key K, load func(context.Context) (V, error)) (V, error) {
	var none V
	for {
		c.mu.Lock()
		if found, ok := c.entries[key]; ok && c.now().Before(found.expires) {
			c.mu.Unlock()
			return found.value, nil
		}
		if err := ctx.Err(); err != nil {
			c.mu.Unlock()
			return none, err
		}
		running, ok := c.running[key]
		if !ok {
			running = &query[V]{done: make(chan struct{})}
			c.running[key] = running
			c.mu.Unlock()
			return c.run(ctx, key, running, load)
		}
		c.mu.Unlock()
		select {
		case <-running.done:
			if running.settled {
				return running.value, running.err
			}
		case <-ctx.Done():
			return none, ctx.Err()
		}
	}
}

// run 查一次，查完（包括 panic）叫醒等着的。
func (c *Cache[K, V]) run(ctx context.Context, key K, q *query[V], load func(context.Context) (V, error)) (V, error) {
	ctx, cancel := outliveCaller(ctx)
	defer cancel()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		// 途中清过的，这里已经不是这一次查询：结果是清之前查的，不记
		if c.running[key] == q {
			delete(c.running, key)
			if q.settled && q.err == nil {
				c.makeRoom()
				c.entries[key] = entry[V]{value: q.value, expires: c.now().Add(c.ttl)}
			}
		}
		close(q.done)
	}()
	q.value, q.err = load(ctx)
	q.settled = q.err == nil || ctx.Err() == nil
	return q.value, q.err
}

// outliveCaller 调用方断开之后还能做完的 ctx，时限不变。没有时限的照旧：不能让一次查询没完没了。
func outliveCaller(ctx context.Context) (context.Context, context.CancelFunc) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(context.WithoutCancel(ctx), deadline)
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

// Clear 全部忘掉，正在进行的查询也不再让后来的等。
func (c *Cache[K, V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
	clear(c.running)
}
