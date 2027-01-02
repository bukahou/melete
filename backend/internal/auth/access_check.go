package auth

import (
	"context"
	"time"

	"github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"

	"github.com/bukahou/melete/backend/internal/ttlcache"
)

const (
	// RevocationLag 踢掉一个人或一台设备、停用一个账号之后，已签出的访问令牌最多还能用多久。
	//
	// 每个请求都要核对令牌还算不算数，查过的记这么久，省掉一页好几个请求的重复查询。在本进程里踢的立刻生效；
	// 在别的副本上踢的、直接改库的，最多晚这么久。
	RevocationLag = 3 * time.Second

	// maxCheckedSessions 同时记着多少条会话的核对结果
	maxCheckedSessions = 10_000
	// accessCheckTimeout 核对一次最多等多久
	accessCheckTimeout = 2 * time.Second
)

// RevocationChecker 按吊销纪元判一张令牌还算不算数（localaccount.RevocationChecker 满足）。查不了时放行并留痕。
type RevocationChecker interface {
	IsRevoked(ctx context.Context, userID account.UserID, issuedAt time.Time) bool
}

// accessChecks 每个请求核对访问令牌：签名与有效期之外，再看两样 ——
//
//   - 吊销纪元：改口令、踢人、登出所有人之前签的一律不认；
//   - 会话：这台设备有没有被登出，账号有没有停用。登出一台、登出其它设备不推纪元（推了，自己这台也要重签），靠的是这一样。
type accessChecks struct {
	revocations RevocationChecker
	sessions    SessionStore
	usable      *ttlcache.Cache[sessionKey, bool]
	events      audit.Observer
}

type sessionKey struct{ userID, sessionID string }

func newAccessChecks(revocations RevocationChecker, sessions SessionStore, events audit.Observer, now func() time.Time) *accessChecks {
	return &accessChecks{
		revocations: revocations, sessions: sessions, events: events,
		usable: ttlcache.New[sessionKey, bool](RevocationLag, maxCheckedSessions, now),
	}
}

// passes 这张令牌还算不算数。库查不了时放行并留痕：令牌本身验过签、没过期，⛔ 不让库抖一下就把所有人登出。
func (c *accessChecks) passes(ctx context.Context, claims Claims) bool {
	if c.revocations.IsRevoked(ctx, account.UserID(claims.UserID), claims.IssuedAt) {
		return false
	}
	if claims.SessionID == "" {
		return true
	}
	key := sessionKey{claims.UserID, claims.SessionID}
	checkCtx, cancel := context.WithTimeout(ctx, accessCheckTimeout)
	defer cancel()
	usable, err := c.usable.Load(checkCtx, key, func(ctx context.Context) (bool, error) {
		return c.sessions.IsUsable(ctx, key.userID, key.sessionID)
	})
	if err != nil {
		if ctx.Err() == nil { // 客户端自己断开的不算查不了
			c.events(ctx, audit.Event{Kind: audit.SessionRevocationCheckUnavailable, UserID: account.UserID(claims.UserID), Detail: err.Error()})
		}
		return true
	}
	return usable
}

// forget 会话刚被结束：记着的核对结果不能再用。
func (c *accessChecks) forget() { c.usable.Clear() }
