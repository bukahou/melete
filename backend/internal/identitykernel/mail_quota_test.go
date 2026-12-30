package identitykernel

import (
	"context"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

// memoryCounters 只够发信限量用的计数：不衰减。
type memoryCounters struct {
	localaccount.CounterStore
	states map[string]localaccount.CounterState
}

func (m memoryCounters) PeekCounter(_ context.Context, dim localaccount.CounterDimension, key string) (localaccount.CounterState, error) {
	return m.states[string(dim)+" "+key], nil
}

func (m memoryCounters) BumpCounter(_ context.Context, dim localaccount.CounterDimension, key string, now time.Time, decay localaccount.CounterDecay) (localaccount.CounterState, error) {
	next := decay.Bump(m.states[string(dim)+" "+key], now)
	m.states[string(dim)+" "+key] = next
	return next, nil
}

func (m memoryCounters) ResetCounter(_ context.Context, dim localaccount.CounterDimension, key string) error {
	delete(m.states, string(dim)+" "+key)
	return nil
}

// 两份各有各的上限；内核按 limit 判，所以每一份交出去的次数要在自己的上限之后才超过它。
func TestMailQuotaShares(t *testing.T) {
	const key = "send:global"
	for _, tc := range []struct{ anyAddress, wantAny, wantOwn int }{{60, 60, 1000}, {1, 1, 1000}, {1000, 1000, 1000}, {5000, 5000, 5000}} {
		q := newMailQuota(memoryCounters{states: map[string]localaccount.CounterState{}}, tc.anyAddress)
		limit := q.window().Limit
		if q.window().Window != time.Hour {
			t.Fatalf("窗口 %v", q.window().Window)
		}
		allowed := func(ctx context.Context) (n int) {
			for ; n < 6000; n++ { // 照内核的判法：先读，没到上限才计，计完不能超过上限
				if state, _ := q.PeekCounter(ctx, localaccount.CounterSendGlobal, key); state.Count >= limit {
					break
				}
				if state, _ := q.BumpCounter(ctx, localaccount.CounterSendGlobal, key, time.Now(), localaccount.CounterDecay{}); state.Count > limit {
					break
				}
			}
			return n
		}
		ctx := context.Background()
		if got := allowed(ctx); got != tc.wantAny {
			t.Errorf("配 %d：注册与验证邮箱放行 %d 封，期望 %d", tc.anyAddress, got, tc.wantAny)
		}
		if got := allowed(WithMailShare(ctx, OwnAddressMail)); got != tc.wantOwn {
			t.Errorf("配 %d：注册刷满之后，找回放行 %d 封，期望 %d", tc.anyAddress, got, tc.wantOwn)
		}
		if err := q.ResetCounter(ctx, localaccount.CounterSendGlobal, key); err != nil {
			t.Fatal(err)
		}
		if state, _ := q.PeekCounter(ctx, localaccount.CounterSendGlobal, key); state.Count != 0 {
			t.Errorf("清掉之后还有 %d", state.Count)
		}
		if state, _ := q.PeekCounter(WithMailShare(ctx, OwnAddressMail), localaccount.CounterSendGlobal, key); state.Count == 0 {
			t.Error("清掉一份，另一份也没了")
		}
	}
}

// 按地址、按来源的计数不分份，次数原样。
func TestMailQuotaLeavesOtherDimensionsAlone(t *testing.T) {
	inner := memoryCounters{states: map[string]localaccount.CounterState{}}
	q, ctx := newMailQuota(inner, 60), WithMailShare(context.Background(), OwnAddressMail)
	for _, dim := range localaccount.AllCounterDimensions() {
		if dim == localaccount.CounterSendGlobal {
			continue
		}
		if state, _ := q.BumpCounter(context.Background(), dim, "k", time.Now(), localaccount.CounterDecay{}); state.Count != 1 {
			t.Errorf("%s：%d", dim, state.Count)
		}
		if state, _ := q.PeekCounter(ctx, dim, "k"); state.Count != 1 {
			t.Errorf("%s 分了份", dim)
		}
	}
}
