package ttlcache

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const key = "键"

func newCache() *Cache[string, string] { return New[string, string](3*time.Second, 10, time.Now) }

// answer 一次 Load 的结果。
type answer struct {
	value string
	err   error
	took  time.Duration
}

// ask 另起一个请求去查，结果送进返回的通道。
func ask(ctx context.Context, c *Cache[string, string], load func(context.Context) (string, error)) <-chan answer {
	out := make(chan answer, 1)
	go func() {
		began := time.Now()
		value, err := c.Load(ctx, key, load)
		out <- answer{value, err, time.Since(began)}
	}()
	return out
}

// slowly 花 d 查出 value；查询被取消或到了时限时说出错。
func slowly(queries *atomic.Int64, d time.Duration, value string) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		queries.Add(1)
		select {
		case <-time.After(d):
			return value, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// 同一个键同时只查一次，其余的等它；过期那一刻也一样。
func TestConcurrentLoadsShareOneQuery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCache()
		for round, value := range []string{"第一次", "过期之后"} {
			var queries atomic.Int64
			var waiting []<-chan answer
			for range 50 {
				waiting = append(waiting, ask(t.Context(), c, slowly(&queries, 20*time.Millisecond, value)))
			}
			for _, w := range waiting {
				if got := <-w; got.value != value || got.err != nil {
					t.Errorf("第 %d 轮得到 %q %v", round+1, got.value, got.err)
				}
			}
			if n := queries.Load(); n != 1 {
				t.Errorf("第 %d 轮查了 %d 次", round+1, n)
			}
			time.Sleep(3 * time.Second)
		}
	})
}

// 不同的键互不等。
func TestDifferentKeysDoNotWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCache()
		var queries atomic.Int64
		first := ask(t.Context(), c, slowly(&queries, time.Minute, "慢的"))
		synctest.Wait()
		began := time.Now()
		if v, err := c.Load(t.Context(), "另一个键", slowly(&queries, time.Millisecond, "快的")); v != "快的" || err != nil || time.Since(began) > time.Second {
			t.Errorf("得到 %q %v，等了 %v", v, err, time.Since(began))
		}
		<-first
	})
}

// 正在查的那个请求被取消（客户端断开），等着的照样拿到结果。有时限的查询照样做完，不重查；没有时限的跟着停，等着的自己再查。
func TestCancelledLeaderDoesNotHurtOthers(t *testing.T) {
	for label, tc := range map[string]struct {
		limited bool
		queries int64
		took    time.Duration
	}{"有时限": {true, 1, 100 * time.Millisecond}, "没有时限": {false, 2, 130 * time.Millisecond}} {
		t.Run(label, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newCache()
				var queries atomic.Int64
				parent := t.Context()
				if tc.limited {
					limited, cancel := context.WithTimeout(parent, 300*time.Millisecond)
					defer cancel()
					parent = limited
				}
				leaving, leave := context.WithCancel(parent)
				leader := ask(leaving, c, slowly(&queries, 100*time.Millisecond, "查到了"))
				synctest.Wait()
				follower := ask(t.Context(), c, slowly(&queries, 100*time.Millisecond, "查到了"))
				time.Sleep(30 * time.Millisecond)
				leave()
				if got := <-follower; got.value != "查到了" || got.err != nil || got.took != tc.took {
					t.Errorf("等着的：%q %v，等了 %v", got.value, got.err, got.took)
				}
				<-leader
				if n := queries.Load(); n != tc.queries {
					t.Errorf("查了 %d 次", n)
				}
			})
		})
	}
}

// 等着的那个被取消：自己立刻走，查询与别人不受影响。
func TestCancelledWaiterLeavesAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCache()
		var queries atomic.Int64
		leader := ask(t.Context(), c, slowly(&queries, time.Second, "查到了"))
		synctest.Wait()
		leaving, leave := context.WithCancel(t.Context())
		follower := ask(leaving, c, slowly(&queries, time.Second, "查到了"))
		synctest.Wait()
		leave()
		if got := <-follower; !errors.Is(got.err, context.Canceled) || got.took != 0 {
			t.Errorf("走的那个：%v，等了 %v", got.err, got.took)
		}
		if got := <-leader; got.value != "查到了" || got.err != nil {
			t.Errorf("查的那个：%q %v", got.value, got.err)
		}
	})
}

// 每个请求守自己的时限：带头的到时限没查成，晚来的用剩下的时间再查一次，谁也不多等。
func TestLeaderTimeoutDoesNotFailLaterCallers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const limit = 300 * time.Millisecond
		c := newCache()
		var queries atomic.Int64
		stuck := slowly(&queries, time.Hour, "")
		first, cancelFirst := context.WithTimeout(t.Context(), limit)
		defer cancelFirst()
		leader := ask(first, c, stuck)
		time.Sleep(200 * time.Millisecond)
		var later []<-chan answer
		for range 5 {
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			later = append(later, ask(ctx, c, slowly(&queries, 50*time.Millisecond, "第二次查到了")))
		}
		if got := <-leader; !errors.Is(got.err, context.DeadlineExceeded) || got.took != limit {
			t.Errorf("带头的：%v，等了 %v", got.err, got.took)
		}
		for _, w := range later {
			if got := <-w; got.value != "第二次查到了" || got.err != nil || got.took > limit {
				t.Errorf("晚来的：%q %v，等了 %v", got.value, got.err, got.took)
			}
		}
		if n := queries.Load(); n != 2 {
			t.Errorf("查了 %d 次", n)
		}
	})
}

// 查失败：同时等着的都拿到这个错误，不记，下一个重查。
func TestFailureIsSharedButNotKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCache()
		broken := errors.New("库坏了")
		var queries atomic.Int64
		fail := func(context.Context) (string, error) {
			queries.Add(1)
			time.Sleep(10 * time.Millisecond)
			return "", broken
		}
		one, two := ask(t.Context(), c, fail), ask(t.Context(), c, fail)
		if a, b := <-one, <-two; !errors.Is(a.err, broken) || !errors.Is(b.err, broken) || queries.Load() != 1 {
			t.Errorf("得到 %v、%v，查了 %d 次", a.err, b.err, queries.Load())
		}
		if got := <-ask(t.Context(), c, slowly(&queries, 0, "好了")); got.value != "好了" || got.err != nil {
			t.Errorf("得到 %q %v", got.value, got.err)
		}
	})
}

// 查询途中清过：清之后来的不能拿清之前开始查的结果（刚踢掉的人要立刻失效）。
func TestClearCutsOffQueryInFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCache()
		var queries atomic.Int64
		before := ask(t.Context(), c, slowly(&queries, 100*time.Millisecond, "还能用"))
		synctest.Wait()
		c.Clear()
		after := ask(t.Context(), c, slowly(&queries, 10*time.Millisecond, "已失效"))
		if got := <-after; got.value != "已失效" {
			t.Errorf("清之后来的拿到 %q", got.value)
		}
		<-before
		if got := <-ask(t.Context(), c, slowly(&queries, 0, "又查了一次")); got.value != "已失效" {
			t.Errorf("清之前的那次查询改掉了后来记下的：%q", got.value)
		}
	})
}

// 查询途中 panic：等着的自己再查，不会一直等。
func TestPanickingQueryDoesNotStrandOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newCache()
		var queries atomic.Int64
		gone := make(chan any, 1)
		go func() {
			defer func() { gone <- recover() }()
			_, _ = c.Load(t.Context(), key, func(context.Context) (string, error) {
				time.Sleep(10 * time.Millisecond)
				panic("坏了")
			})
		}()
		synctest.Wait()
		follower := ask(t.Context(), c, slowly(&queries, 10*time.Millisecond, "自己查到了"))
		if got := <-follower; got.value != "自己查到了" || got.err != nil {
			t.Errorf("等着的：%q %v", got.value, got.err)
		}
		if <-gone == nil {
			t.Error("panic 要照样往外抛")
		}
	})
}
