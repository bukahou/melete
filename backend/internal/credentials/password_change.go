package credentials

import (
	"context"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/identitykernel"
	"github.com/bukahou/melete/backend/internal/letters"
)

// 登录着的人改密码：凭寄到本人邮箱的验证码，不要旧密码。改完全部设备都要用新密码重新登录，包括这一台。
//
// 内核的「改口令」一定要旧口令，所以借找回那一套：往验证过的邮箱寄码，凭码设新口令。与找回只差两处 ——
// 地址从库里取（⛔ 不收页面给的，否则登录着的人能替别人改），信另有一种（letters.ForPasswordChange）。

// PasswordChanged 改好密码之后的结果。
type PasswordChanged struct {
	// Device 这台设备该存的新的整段凭据：旧的随旧密码作废了；空 = 不动原来的
	Device localaccount.DeviceCredentials
	// Breached 见 PasswordSet
	Breached bool
}

// SendPasswordChangeCode 改密码的第一步：往这个人验证过的邮箱寄验证码。
func (s *Service) SendPasswordChangeCode(ctx context.Context, who Caller, device Device) error {
	address, err := s.passwordChangeAddress(ctx, who.UserID)
	if err != nil {
		return err
	}
	ctx = letters.ForPasswordChange(identitykernel.WithMailShare(ctx, identitykernel.OwnAddressMail))
	return s.kernel.Recovery.Start(ctx, localaccount.RecoveryStart{Address: address, Device: device.Credential})
}

// ChangePassword 改密码的第二步。寄码之后邮箱换过、密码换过的，码都作废。
func (s *Service) ChangePassword(ctx context.Context, who Caller, code, newPassword string, device Device) (PasswordChanged, error) {
	address, err := s.passwordChangeAddress(ctx, who.UserID)
	if err != nil {
		return PasswordChanged{}, err
	}
	step, err := s.kernel.Recovery.Complete(letters.ForPasswordChange(ctx), localaccount.RecoveryCompletion{
		Address: address, Code: code, NewPassword: newPassword, Device: device.Credential,
	})
	if err != nil {
		return PasswordChanged{}, err
	}
	// 内核交回的是「可以直接登录了」，这里不建会话：每台设备都要用新密码登录
	return PasswordChanged{Device: step.Device, Breached: breached(step.Advice)}, nil
}

// passwordChangeAddress 验证码寄到哪：这个人存着的、验证过的邮箱。
func (s *Service) passwordChangeAddress(ctx context.Context, userID string) (string, error) {
	user, err := s.localUser(ctx, userID)
	if err != nil {
		return "", err
	}
	able, err := s.canChangePassword(ctx, user)
	if err != nil {
		return "", err
	}
	if !able {
		return "", localaccount.NewError(localaccount.CodeMethodNotAllowed, "没有密码，或没有验证过的邮箱")
	}
	return user.Email, nil
}

// canChangePassword 有密码、也有验证过的邮箱的才改得了。没有密码的（还没凭设定码设过）由管理员发设定码。
func (s *Service) canChangePassword(ctx context.Context, user *kernel.User) (bool, error) {
	if user.Email == "" || !user.EmailVerified {
		return false, nil
	}
	record, err := s.local.LoadPassword(ctx, user.ID)
	if err != nil {
		return false, unavailable("读密码", err)
	}
	return record.Hash != "", nil
}
