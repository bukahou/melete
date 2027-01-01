package sourcelimit

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type limiterAt struct {
	*Limiter
	clock time.Time
}

func newLimiterAt(perMinute, burst int) *limiterAt {
	l := &limiterAt{clock: time.Unix(1_700_000_000, 0)}
	l.Limiter = NewLimiter(Quota{PerMinute: perMinute, Burst: burst}, Notes{}, WithClock(func() time.Time { return l.clock }))
	return l
}

func (l *limiterAt) allowed(source string) bool { return l.Admit(context.Background(), source) == 0 }

// drain 把一个来源的额度用光 (下一次必被拦)。
func (l *limiterAt) drain(t *testing.T, source string) {
	t.Helper()
	for range 1000 {
		if !l.allowed(source) {
			return
		}
	}
	t.Fatal("连着来 1000 次都没有被拦")
}

// 换着大量来源刷：记录表不超过上限；一直在刷的那个来源不会因此被挤出去而重新拿到额度；安静下来后表会清掉。
func TestTableIsBoundedAndCleaned(t *testing.T) {
	l := newLimiterAt(60, 5)
	l.maxSources = 1000
	l.drain(t, "attacker")
	for i := range 50_000 {
		l.allowed(fmt.Sprintf("source-%d", i))
		if size := l.size(); size > 1000 {
			t.Fatalf("第 %d 个来源后表里有 %d 条, 上限 1000", i+1, size)
		}
		if i%500 == 0 && l.allowed("attacker") {
			t.Fatalf("第 %d 个来源后, 一直在刷的来源重新拿到了额度", i+1)
		}
	}
	if l.size() != 1000 {
		t.Fatalf("对照: 应该装满过, 实际 %d 条", l.size())
	}
	l.clock = l.clock.Add(time.Hour)
	l.allowed("a")
	if size := l.size(); size != 1 {
		t.Errorf("一小时没动静的来源应清掉, 只剩刚来的 1 条, 实际 %d 条", size)
	}
}

// 清理不能变成「等一会儿就重置」：还没恢复满的来源不清。
func TestNotRefilledIsKept(t *testing.T) {
	l := newLimiterAt(1, 100) // 恢复满要 100 分钟
	l.drain(t, "a")
	l.clock = l.clock.Add(50 * time.Minute)
	allowed := 0
	for range 200 {
		if l.allowed("a") {
			allowed++
		}
	}
	if allowed != 50 {
		t.Errorf("过了 50 分钟应恢复 50 次, 实际 %d 次", allowed)
	}
}

func TestConcurrentAdmitDoesNotOvershoot(t *testing.T) {
	l := newLimiterAt(60, 100)
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for worker := range 50 {
		wg.Go(func() {
			for i := range 40 {
				if l.allowed("a") {
					allowed.Add(1)
				}
				l.allowed(fmt.Sprintf("other-%d", (worker*40+i)%250))
			}
		})
	}
	wg.Wait()
	if allowed.Load() != 100 {
		t.Errorf("时钟不动, 允许连着 100 次, 实际放行 %d 次", allowed.Load())
	}
}

// 认不出来源的不限，也不算成同一个来源。
func TestUnknownSourceIsNotLimited(t *testing.T) {
	l := newLimiterAt(60, 5)
	for range 500 {
		if !l.allowed("") {
			t.Fatal("认不出来源的请求不该互相影响")
		}
	}
	l.drain(t, "a") // 对照
}

func TestMalformedQuotaIsRejected(t *testing.T) {
	var q Quota
	if err := q.UnmarshalText([]byte("60/30")); err != nil || q != (Quota{PerMinute: 60, Burst: 30}) {
		t.Fatalf("得到 %+v (%v)", q, err)
	}
	for _, text := range []string{"", "60", "60/", "/30", "0/30", "60/0", "-1/5", "60/30/10", "六十/30", "off"} {
		q := Quota{PerMinute: 1, Burst: 1}
		if err := q.UnmarshalText([]byte(text)); err == nil || q != (Quota{PerMinute: 1, Burst: 1}) {
			t.Errorf("%q 应报错且不改原值, 得到 %+v (%v)", text, q, err)
		}
	}
}

func TestWholeSeconds(t *testing.T) {
	for wait, want := range map[time.Duration]int{0: 1, time.Millisecond: 1, time.Second: 1, 1100 * time.Millisecond: 2, 10*time.Second + time.Nanosecond: 10} {
		if got := WholeSeconds(wait); got != want {
			t.Errorf("%v: 得到 %d, 期望 %d", wait, got, want)
		}
	}
}
