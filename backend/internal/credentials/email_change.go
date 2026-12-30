package credentials

import (
	"context"
	"log/slog"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/auth"
)

// 登录只认验证过的邮箱，所以它验证过就不能再换。没验证过的（以前建的账号）还能去验证它，或换一个再验证。

// CodeEmailUnchangeable 邮箱验证过了，不能再换。内核没有这条规则，码是本应用的。
const CodeEmailUnchangeable localaccount.Code = "email_unchangeable"

var errEmailUnchangeable = localaccount.NewError(CodeEmailUnchangeable, "邮箱验证过了，不能再换")

func emailSettled(user *kernel.User) bool { return user.Email != "" && user.EmailVerified }

// userWithOpenEmail 登录着的人的账号；邮箱已经验证过的是 errEmailUnchangeable。
// ⛔ 两步都要问：要了验证码之后，邮箱可能在别处（凭寄到的设定码设密码）验证过了。
func (s *Service) userWithOpenEmail(ctx context.Context, userID string) error {
	user, err := s.localUser(ctx, userID)
	if err != nil {
		return err
	}
	if emailSettled(user) {
		return errEmailUnchangeable
	}
	return nil
}

// EmailChanged 验证好邮箱之后的结果。
type EmailChanged struct {
	Email string
	// Session 这台设备换的新令牌，旧的不能再用；nil = 没换成（邮箱已经写好了），要重新登录
	Session *auth.Pair
}

// SendEmailChangeCode 验证邮箱的第一步：往地址寄验证码。这条会话要在不久前认证过，不够新的是 reauth_required。
//
// 地址已经属于别的账号时照样寄：到第二步（已经证明收得到这个地址的信）才说被占。
func (s *Service) SendEmailChangeCode(ctx context.Context, who Caller, newEmail string) error {
	if err := s.userWithOpenEmail(ctx, who.UserID); err != nil {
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

// ConfirmEmailChange 验证邮箱的第二步：验码、写入、踢掉其他设备，这台换新的令牌（认证时刻照旧：这一步没有再核对密码）。
func (s *Service) ConfirmEmailChange(ctx context.Context, who Caller, code string) (EmailChanged, error) {
	if err := s.userWithOpenEmail(ctx, who.UserID); err != nil {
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
		// 该写的已经写了，不算失败
		slog.WarnContext(ctx, "邮箱验证好了，但给这台设备换新令牌失败，要重新登录", "user_id", who.UserID, "err", err)
		out.Session = nil
	}
	return out, nil
}
