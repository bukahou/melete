package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/session"
)

// Refresh 用续期令牌换一对新的。
//
// # 次序：换令牌 → 读吊销纪元 → 再读一次账号 → 签令牌
//
// 停用、改口令与它并行时的道理同 StartSession；恰好在换令牌之后才踢会话的，签出的令牌由每个请求对会话的核对拦下。
func (s *Service) Refresh(ctx context.Context, refreshToken string) (*Pair, error) {
	next, current, outcome, err := s.sessions.Renew(ctx, refreshToken)
	if err != nil {
		return nil, err // ⛔ 库的故障不当成令牌失效，更不当成重放
	}
	switch outcome {
	case session.Renewed:
	case session.RenewReplayed:
		s.evictReplayed(ctx, current.UserID)
		return nil, ErrRevoked
	default:
		s.events(ctx, audit.Event{Kind: audit.SessionRefreshRejected, UserID: kernel.UserID(current.UserID)})
		return nil, ErrRevoked
	}

	epochs := s.tokens.loadEpochs(ctx, current.UserID)
	a, err := s.accounts.FindByID(ctx, current.UserID)
	if err != nil && !errors.Is(err, account.ErrNotFound) {
		return nil, fmt.Errorf("续期时读账号: %w", err)
	}
	if !a.CanLogin() {
		s.discard(ctx, current.UserID, current.ID)
		s.events(ctx, audit.Event{Kind: audit.SessionAccountInactive, UserID: kernel.UserID(current.UserID)})
		return nil, ErrRevoked
	}
	// ⚠️ 比会话建立的时刻，不比换令牌的时刻：后者每次续期都更新，改口令之后续一次就洗白了
	if current.CreatedAt.Before(a.PasswordChangedAt) {
		s.discard(ctx, current.UserID, current.ID)
		s.events(ctx, audit.Event{Kind: audit.SessionRefreshRejected, UserID: kernel.UserID(current.UserID), Reason: "password_changed"})
		return nil, ErrRevoked
	}
	return s.pairOf(a, next, current.ID, epochs)
}

const evictAttempts = 3

// evictReplayed 已经换下的续期令牌又来了：有两方拿着同一条会话，分不清哪一方是本人，全部踢掉、重新登录。
//
// ⛔ 只拒绝这一次是不够的：偷到令牌的一方先用、本人后到时，被拒的是本人，偷的那一方反而能一直续下去。
// 内核踢会话那一步出错时还没推吊销纪元，所以要再来，直到成功；不随请求取消。
func (s *Service) evictReplayed(ctx context.Context, userID string) {
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	defer s.checks.forget()
	s.events(ctx, audit.Event{Kind: audit.SessionReplayDetected, UserID: kernel.UserID(userID)})
	var err error
	for range evictAttempts {
		if _, err = s.evictor.RevokeSessions(settleCtx, kernel.UserID(userID), "refresh_replayed"); err == nil {
			return
		}
	}
	slog.ErrorContext(ctx, "续期令牌被重放，但没能踢掉这个人的会话，它们仍然有效", "user_id", userID, "err", err)
}

// Logout 登出这台设备。幂等：已经失效的令牌再登出一次也成功 —— 报错会让「这张令牌存在过」变得看得出来。
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	defer s.checks.forget()
	return s.sessions.EndByToken(ctx, refreshToken)
}

// ListSessions 我的登录设备。
func (s *Service) ListSessions(ctx context.Context, userID string) ([]session.Session, error) {
	return s.sessions.List(ctx, userID)
}

// RevokeOtherSessions 登出其它设备，返回几台。⚠️ keepSessionID 只能来自当前这张访问令牌，⛔ 不能由客户端指定，
// 否则谁都能造一个「保留别人的、踢掉我的」的请求。
func (s *Service) RevokeOtherSessions(ctx context.Context, userID, keepSessionID string) (int, error) {
	defer s.checks.forget()
	n, err := s.sessions.RevokeOtherSessions(ctx, kernel.UserID(userID), keepSessionID)
	if err != nil {
		return 0, err
	}
	s.events(ctx, audit.Event{Kind: audit.SessionRevoked, UserID: kernel.UserID(userID), Reason: "other_devices", Count: n})
	return n, nil
}
