package credentials

import (
	"context"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/identitykernel"
)

// Recovery 找回的第二步：凭 Email + Code，或凭信里链接带的随机串 Link，正好给一种。
type Recovery struct {
	Email, Code string
	Link        localaccount.RecoveryLinkToken
	NewPassword string
	Device      Device
}

// SetupAcceptance 凭管理员给的设定码设密码。Identifier 是邮箱：验证过的，或设定码寄到的那一个。
type SetupAcceptance struct {
	Identifier, Code, NewPassword string
	Device                        Device
}

// SendRecoveryCode 找回的第一步：往邮箱寄验证码与链接。这个邮箱有没有账号都成功；出错的只有与账号无关的几种（被限、发不出信）。
func (s *Service) SendRecoveryCode(ctx context.Context, email string, device Device) error {
	return s.kernel.Recovery.Start(identitykernel.WithMailShare(ctx, identitykernel.OwnAddressMail),
		localaccount.RecoveryStart{Address: email, Device: device.Credential})
}

// Recover 找回的第二步：设新密码，踢掉全部登录，接着登录这台设备。
func (s *Service) Recover(ctx context.Context, in Recovery) (PasswordSet, error) {
	byCode, byLink := in.Email != "" || in.Code != "", in.Link != ""
	if byCode == byLink {
		return PasswordSet{}, localaccount.NewError(localaccount.CodeInvalidRequest, "凭邮箱与验证码，或凭信里的链接，要正好给一种")
	}
	watched, checked := account.WatchPassword(ctx)
	step, err := s.kernel.Recovery.Complete(watched, localaccount.RecoveryCompletion{
		Address: in.Email, Code: in.Code, Link: in.Link, NewPassword: in.NewPassword, Device: in.Device.Credential,
	})
	if err != nil {
		return PasswordSet{}, err
	}
	return s.signInWithNewPassword(ctx, step, checked, in.Device), nil
}

// AcceptSetupCode 凭设定码设密码（管理员新建的账号，或管理员发起的重置），接着登录这台设备。没开放注册时也能用。
func (s *Service) AcceptSetupCode(ctx context.Context, in SetupAcceptance) (PasswordSet, error) {
	watched, checked := account.WatchPassword(ctx)
	step, err := s.kernel.Registration.AcceptSetup(watched, localaccount.SetupAcceptance{
		Identifier: in.Identifier, Code: in.Code, Password: in.NewPassword, Device: in.Device.Credential,
	})
	if err != nil {
		return PasswordSet{}, err
	}
	return s.signInWithNewPassword(ctx, step, checked, in.Device), nil
}
