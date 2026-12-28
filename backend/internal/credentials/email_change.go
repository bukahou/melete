package credentials

import (
	"context"
	"log/slog"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/auth"
)

// EmailChanged 换好邮箱之后的结果。
type EmailChanged struct {
	Email string
	// Session 这台设备换的新令牌，旧的不能再用；nil = 没换成（邮箱已经换好了），要重新登录
	Session *auth.Pair
}

// SendEmailChangeCode 换邮箱的第一步：往新地址寄验证码。这条会话要在不久前认证过，不够新的是 reauth_required。
//
// 新地址已经属于别的账号时照样寄：到第二步（已经证明收得到这个地址的信）才说被占。
// 现在的邮箱还没验证过的，填同一个地址就是去验证它。
func (s *Service) SendEmailChangeCode(ctx context.Context, who Caller, newEmail string) error {
	if _, err := s.localUser(ctx, who.UserID); err != nil {
		return err
	}
	at, err := s.authenticatedAt(ctx, who)
	if err != nil {
		return err
	}
	return s.kernel.Identifiers.StartEmailChange(ctx, localaccount.Authentication{
		UserID: kernel.UserID(who.UserID), At: at, Methods: []localaccount.MethodKind{localaccount.MethodPassword}, Level: localaccount.AssuranceAAL1,
	}, newEmail)
}

// ConfirmEmailChange 换邮箱的第二步：验码、写入、通知旧地址、踢掉其他设备，这台换新的令牌（认证时刻照旧：这一步没有再核对密码）。
func (s *Service) ConfirmEmailChange(ctx context.Context, who Caller, code string) (EmailChanged, error) {
	if _, err := s.localUser(ctx, who.UserID); err != nil {
		return EmailChanged{}, err
	}
	changed, err := s.kernel.Identifiers.ConfirmEmailChange(ctx, localaccount.EmailChangeConfirm{
		UserID: kernel.UserID(who.UserID), Code: code, KeepSession: who.SessionID,
	})
	if err != nil {
		return EmailChanged{}, err
	}
	out := EmailChanged{Email: changed.NewAddress}
	if out.Session, err = s.signIns.Reissue(ctx, who.UserID, who.SessionID, time.Time{}, changed.ReissueAt); err != nil {
		// 该换的已经换了，不算失败
		slog.WarnContext(ctx, "邮箱换好了，但给这台设备换新令牌失败，要重新登录", "user_id", who.UserID, "err", err)
		out.Session = nil
	}
	return out, nil
}
