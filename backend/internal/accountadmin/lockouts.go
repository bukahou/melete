package accountadmin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/access"
	"github.com/bukahou/melete/backend/internal/clientsource"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 登录锁定。算不算锁着、到什么时候，只问登录用的那一份规则（ThrottleRules.Hold），⛔ 不在这里另写阈值与衰减，
// 也不能只看次数：衰减完的计数要一两天后才清掉。
//
// 两种锁都是「密码对了也登不进」：账号锁着时谁都登不进这个账号（登录过的设备除外），来源锁着时从那里谁都登不进。

// Lockout 一处锁定现在的样子。
type Lockout struct {
	// Failures 记着几次失败
	Failures int
	// Until 之后没有新的失败的话，这时自己解开
	Until time.Time
}

// merge 同一个人的几条锁定（邮箱的几种写法）合成一条：要等最晚的那条解开才登得进。
// 次数取大的：同一次失败在几条上各记一次，不能相加。
func (l Lockout) merge(other *Lockout) *Lockout {
	if other != nil {
		l.Failures = max(l.Failures, other.Failures)
		if other.Until.After(l.Until) {
			l.Until = other.Until
		}
	}
	return &l
}

// AccountLockout 一个锁着的账号。
type AccountLockout struct {
	Account CounterOwner
	Lockout
}

// AddressLockout 一个锁着的来源；Address 就是计数的键（clientsource.KeyOf），解锁时原样交回来。
type AddressLockout struct {
	Address string
	Lockout
}

// Lockouts 现在锁着的，都是最晚解开的在前。
type Lockouts struct {
	Accounts  []AccountLockout
	Addresses []AddressLockout
	// UnknownNames 另有几个填进邮箱那一格的东西锁着、但没有这样的账号。⛔ 只给个数：可能是误填的口令
	UnknownNames int
}

// heldCounter 一条现在真的锁着的计数。
type heldCounter struct {
	LoginCounter
	lockout Lockout
}

func (s *Service) held(dim localaccount.CounterDimension, counters []LoginCounter) []heldCounter {
	now := s.Clock()
	var out []heldCounter
	for _, c := range counters {
		if until := s.Rules.Hold(dim, c.State, now).LockedUntil; !until.IsZero() {
			out = append(out, heldCounter{c, Lockout{Failures: c.State.Count, Until: until}})
		}
	}
	return out
}

// heldCounters 现在锁着的账号计数；owner 不是空串时只要他的。
func (s *Service) heldCounters(ctx context.Context, owner userid.UserID) ([]heldCounter, error) {
	counters, err := s.Counters.AccountCounters(ctx, s.lockable(s.Rules.Threshold), owner)
	return s.held(localaccount.CounterLoginAccount, counters), err
}

// lockable 可能锁着的计数：没到门槛的、起点早到一定已经解开了的，不用读。
func (s *Service) lockable(threshold int) CounterFilter {
	return CounterFilter{MinFailures: threshold, Since: s.Clock().Add(-s.Rules.MaxLockout)}
}

// ListLockouts 见 Lockouts。
func (s *Service) ListLockouts(ctx context.Context, operator credentials.Caller) (Lockouts, error) {
	if err := s.Users.RequireAdmin(ctx, userid.UserID(operator.UserID)); err != nil {
		return Lockouts{}, err
	}
	held, err := s.heldCounters(ctx, "")
	if err != nil {
		return Lockouts{}, err
	}
	var out Lockouts
	at, unknown := map[userid.UserID]int{}, map[string]bool{}
	for _, h := range held {
		if h.Owner == nil {
			unknown[strings.ToLower(h.LoginName)] = true // 同一个名字记着几条（原文、折叠大小写之后的），只算一个
			continue
		}
		if i, seen := at[h.Owner.ID]; seen {
			out.Accounts[i].Lockout = *h.lockout.merge(&out.Accounts[i].Lockout)
			continue
		}
		at[h.Owner.ID] = len(out.Accounts)
		out.Accounts = append(out.Accounts, AccountLockout{Account: *h.Owner, Lockout: h.lockout})
	}
	out.UnknownNames = len(unknown)
	sources, err := s.Counters.SourceCounters(ctx, s.lockable(s.Rules.SourceThreshold))
	if err != nil {
		return Lockouts{}, err
	}
	for _, h := range s.held(localaccount.CounterLoginSource, sources) {
		out.Addresses = append(out.Addresses, AddressLockout{Address: h.Key, Lockout: h.lockout})
	}
	slices.SortStableFunc(out.Accounts, func(a, b AccountLockout) int { return b.Until.Compare(a.Until) })
	slices.SortStableFunc(out.Addresses, func(a, b AddressLockout) int { return b.Until.Compare(a.Until) })
	return out, nil
}

// UnlockAccount 提前解开一个账号的锁定。false = 本来就没锁着，什么都没动。
//
// 登录过的设备自己的计数不清：它们不受别人影响，也认不出是哪几台。
func (s *Service) UnlockAccount(ctx context.Context, operator credentials.Caller, target userid.UserID) (bool, error) {
	if err := s.requireRecentAdmin(ctx, operator); err != nil {
		return false, err
	}
	user, err := s.Users.FindUser(ctx, target)
	if err != nil {
		return false, err
	}
	held, err := s.heldCounters(ctx, target)
	if err != nil || len(held) == 0 {
		return false, err
	}
	ctx, cancel := s.asOperator(ctx, operator)
	defer cancel()
	// 锁得住的只有填着邮箱的账号；计数对上他，靠的也是这个邮箱
	if err := s.Kernel.Unlock(ctx, localaccount.Identifier{Kind: localaccount.IdentifierEmail, Value: user.Email}); err != nil {
		return false, err
	}
	// 内核清的是账号存着的写法与它的折叠；别人换着大小写提交的那些原文另有计数，也一起清
	for _, h := range held {
		if err := s.LoginCounters.ResetCounter(ctx, localaccount.CounterLoginAccount, h.Key); err != nil {
			return false, fmt.Errorf("清登录失败的计数: %w", err)
		}
	}
	return true, nil
}

// UnlockAddress 提前解开一个来源的锁定。false = 本来就没锁着。
func (s *Service) UnlockAddress(ctx context.Context, operator credentials.Caller, address string) (bool, error) {
	if err := s.requireRecentAdmin(ctx, operator); err != nil {
		return false, err
	}
	key := clientsource.KeyOf(address)
	if key == "" {
		return false, nil
	}
	state, err := s.LoginCounters.PeekCounter(ctx, localaccount.CounterLoginSource, key)
	if err != nil {
		return false, fmt.Errorf("读来源的登录失败计数: %w", err)
	}
	if len(s.held(localaccount.CounterLoginSource, []LoginCounter{{Key: key, State: state}})) == 0 {
		return false, nil
	}
	ctx, cancel := s.asOperator(ctx, operator)
	defer cancel()
	if err := s.LoginCounters.ResetCounter(ctx, localaccount.CounterLoginSource, key); err != nil {
		return false, fmt.Errorf("清来源的登录失败计数: %w", err)
	}
	// 内核没有解开来源的方法，直接清它的计数，所以它也不发事件
	s.Log.InfoContext(ctx, "管理员解开了一个来源的登录锁定", "event", string(audit.AccountUnlocked), "actor", operator.UserID, "source", key)
	return true, nil
}

var _ Directory = (access.Service)(nil)
