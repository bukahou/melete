// Package sourcelimit 按来源限频率：每个来源一个令牌桶。
//
// 次数记在本进程里：有几个副本，实际放行的上限就是几倍。它挡的是反复刷，不是精确的配额。
package sourcelimit

import (
	"container/list"
	"context"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	// defaultMaxSources 同时记着多少个来源；一条几百字节，装满也只有几 MB。
	defaultMaxSources = 10_000
	// logInterval 同一件事 (某个来源被拦 / 认不出来源) 多久记一条日志。
	logInterval = time.Minute
)

// Quota 一个来源的额度：平均每分钟最多 PerMinute 次，允许一口气连着 Burst 次。两个都必须大于 0。
type Quota struct {
	PerMinute, Burst int
}

// UnmarshalText 供配置库解析："60/30" = 每分钟 60 次，可连着 30 次。写错或不是正数的报错，⛔ 不静默当成不限。
func (q *Quota) UnmarshalText(text []byte) error {
	perMinute, burst, ok := strings.Cut(string(text), "/")
	var parsed Quota
	var err error
	if ok {
		if parsed.PerMinute, err = strconv.Atoi(strings.TrimSpace(perMinute)); err == nil {
			parsed.Burst, err = strconv.Atoi(strings.TrimSpace(burst))
		}
	}
	if !ok || err != nil || parsed.PerMinute <= 0 || parsed.Burst <= 0 {
		return fmt.Errorf("%q 不是合法的额度, 要写成「每分钟几次/最多连着几次」, 如 60/30, 都大于 0", text)
	}
	*q = parsed
	return nil
}

func (q Quota) String() string { return fmt.Sprintf("%d/%d", q.PerMinute, q.Burst) }

// Notes 这个限流器写日志用的说法。告警认 event 字段。
type Notes struct {
	Denied, DeniedEvent         string
	Unresolved, UnresolvedEvent string
	// Attrs 每条日志都带的字段
	Attrs []any
}

// Limiter 每个来源一个令牌桶 (golang.org/x/time/rate)。
//
// 记录表按「最近来过」排序，两种情况会清：安静到额度早已恢复满的 (清掉与留着没有区别);
// 装满时最久没动静的。一直在刷的来源总在最前面，不会因为表满被挤出去而重新拿到额度。
type Limiter struct {
	perSecond  rate.Limit
	burst      int
	maxSources int
	// idleAfter 多久没动静就清：恢复满的时间 + 一个日志间隔 (让合并的拦截次数还来得及记下)
	idleAfter time.Duration
	now       func() time.Time
	notes     Notes

	mu       sync.Mutex
	bySource map[string]*list.Element
	recent   *list.List // *sourceState, 最前面 = 刚来过
	// nextUnresolvedLog 下一次可以记「认不出来源」的时刻
	nextUnresolvedLog time.Time
}

// sourceState 一个来源的额度与它的日志合并状态。
type sourceState struct {
	source   string
	tokens   *rate.Limiter
	lastSeen time.Time
	denied   int // 上一条日志之后拦了几次
	nextLog  time.Time
}

// Option 构造的可选项 (测试用)。
type Option func(*Limiter)

// WithClock 换时钟。
func WithClock(now func() time.Time) Option { return func(l *Limiter) { l.now = now } }

// NewLimiter 构造。quota 的两项都必须大于 0 (配置经 Quota.UnmarshalText 或自己校验过)。
func NewLimiter(quota Quota, notes Notes, opts ...Option) *Limiter {
	perSecond := float64(quota.PerMinute) / time.Minute.Seconds()
	refill := time.Duration(float64(quota.Burst) / perSecond * float64(time.Second))
	l := &Limiter{
		perSecond:  rate.Limit(perSecond),
		burst:      quota.Burst,
		maxSources: defaultMaxSources,
		idleAfter:  refill + logInterval,
		now:        time.Now,
		notes:      notes,
		bySource:   make(map[string]*list.Element),
		recent:     list.New(),
	}
	for _, o := range opts {
		o(l)
	}
	return l
}

// Admit 给 source 记一次；放行返回 0, 太频繁返回还要等多久。
//
// source 是空串 = 认不出来源：放行并留痕。从公网进来的请求必定带来源地址，客户端造不出「认不出」。
// ⛔ 不把它们算成同一个来源：哪天真的缺了，所有访客会挤在一份额度里，整个功能停掉。
func (l *Limiter) Admit(ctx context.Context, source string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if source == "" {
		l.logUnresolved(ctx, now)
		return 0
	}
	state := l.touch(source, now)
	if state.tokens.AllowN(now, 1) {
		return 0
	}
	l.logDenied(ctx, state, now)
	missing := 1 - state.tokens.TokensAt(now)
	return time.Duration(missing / float64(l.perSecond) * float64(time.Second))
}

// WholeSeconds 还要等多久，给客户端看的整数秒：进一，至少 1。
func WholeSeconds(wait time.Duration) int {
	// 先取整到毫秒再进一：浮点误差不该把 10 秒说成 11 秒
	return max(1, int(math.Ceil(wait.Round(time.Millisecond).Seconds())))
}

// touch 取出 (没有就新建) 一个来源并排到最前面，顺带清掉该清的。调用方持锁。
func (l *Limiter) touch(source string, now time.Time) *sourceState {
	element, known := l.bySource[source]
	if known {
		l.recent.MoveToFront(element)
	} else {
		element = l.recent.PushFront(&sourceState{source: source, tokens: rate.NewLimiter(l.perSecond, l.burst)})
		l.bySource[source] = element
	}
	state := element.Value.(*sourceState)
	state.lastSeen = now
	for oldest := l.recent.Back(); oldest != nil; oldest = l.recent.Back() {
		stale := oldest.Value.(*sourceState)
		if len(l.bySource) <= l.maxSources && now.Sub(stale.lastSeen) <= l.idleAfter {
			break
		}
		l.recent.Remove(oldest)
		delete(l.bySource, stale.source)
	}
	return state
}

// logDenied 同一来源一个间隔记一条，带这期间拦了几次 (每次的 429 另有访问日志)。
func (l *Limiter) logDenied(ctx context.Context, state *sourceState, now time.Time) {
	state.denied++
	if now.Before(state.nextLog) {
		return
	}
	slog.WarnContext(ctx, l.notes.Denied, l.attrs("event", l.notes.DeniedEvent, "source", state.source, "denied", state.denied)...)
	state.denied, state.nextLog = 0, now.Add(logInterval)
}

// logUnresolved 认不出来源而放行的，一个间隔记一条。
func (l *Limiter) logUnresolved(ctx context.Context, now time.Time) {
	if now.Before(l.nextUnresolvedLog) {
		return
	}
	slog.WarnContext(ctx, l.notes.Unresolved, l.attrs("event", l.notes.UnresolvedEvent)...)
	l.nextUnresolvedLog = now.Add(logInterval)
}

func (l *Limiter) attrs(first ...any) []any { return append(first, l.notes.Attrs...) }

func (l *Limiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.bySource)
}
