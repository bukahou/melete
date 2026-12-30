package credentials

import (
	"context"
	"log/slog"
	"strings"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/account"
)

// Registration 注册的第二步。
type Registration struct {
	// Name 名字，必须有；可以和别人一样
	Name                  string
	Email, Code, Password string
	Device                Device
}

// SendRegistrationCode 注册的第一步：往邮箱寄验证码。邮箱已经有账号时照样成功，改为给那个邮箱的主人寄一封提醒 ——
// 发请求的人看不出这个邮箱注册过。名字这一步就核对：不行的话马上说，不用等填完验证码。
func (s *Service) SendRegistrationCode(ctx context.Context, name, email string) error {
	if err := s.registrationOpen(); err != nil {
		return err
	}
	if _, err := tidyName(name); err != nil {
		return err
	}
	return s.kernel.Registration.Start(ctx, localaccount.RegistrationStart{Email: email})
}

// Register 注册的第二步：验码、建号、设密码，接着登录这台设备。
func (s *Service) Register(ctx context.Context, in Registration) (PasswordSet, error) {
	if err := s.registrationOpen(); err != nil {
		return PasswordSet{}, err
	}
	name, err := tidyName(in.Name)
	if err != nil {
		return PasswordSet{}, err
	}
	if strings.EqualFold(in.Password, name) { // 与邮箱相同的由内核拦；名字它不知道
		return PasswordSet{}, errPasswordIsName
	}
	watched, checked := account.WatchPassword(ctx)
	registered, err := s.kernel.Registration.Complete(watched, localaccount.Registration{
		Email: in.Email, Code: in.Code, Password: in.Password, Name: name, Device: in.Device.Credential,
	})
	if err != nil {
		if registered != nil && s.passwordWritten(ctx, registered) {
			return PasswordSet{}, nil // 账号与密码都有了，只差登录
		}
		return PasswordSet{}, err
	}
	return s.signInWithNewPassword(ctx, registered.Step, checked, in.Device), nil
}

var errPasswordIsName = &localaccount.Error{
	Code: localaccount.CodePasswordRejected, Problems: []localaccount.PasswordProblem{{Field: "password", Problem: localaccount.ProblemSameAsIdentifier}},
}

// passwordWritten 账号建好了、之后某一步出了错：密码写进去没有。没写进去的，本人自己补不上
// （找回只给有密码的账号，再注册一次只会收到「已经有账号」的提醒），要管理员发设定码。
func (s *Service) passwordWritten(ctx context.Context, registered *localaccount.Registered) bool {
	record, err := s.local.LoadPassword(context.WithoutCancel(ctx), registered.UserID)
	if err == nil && record.Hash != "" {
		return true
	}
	slog.ErrorContext(ctx, "账号建好了，但密码没写进去，要由管理员发设定码", "user_id", string(registered.UserID), "err", err)
	return false
}

func (s *Service) registrationOpen() error {
	if s.kernel.Policy().Registration != localaccount.RegistrationOpen {
		return localaccount.NewError(localaccount.CodeAdmissionDenied, "没有开放注册")
	}
	return nil
}

// CheckNewAccount 管理员替别人建号之前核对名字（与自己注册同一套）与邮箱，返回名字存下来的样子。
//
// 已经有账号填着这个邮箱的一律不建，没验证过的也算：两个账号填着同一个，寄过去的设定码分不出是给谁的，谁也设不了密码。
func (s *Service) CheckNewAccount(ctx context.Context, name, email string) (string, error) {
	name, err := tidyName(name)
	if err != nil {
		return "", err
	}
	if email == "" {
		return "", localaccount.NewError(localaccount.CodeInvalidEmail, "没有邮箱就登录不了")
	}
	used, err := s.local.EmailOnFile(ctx, email)
	if err != nil {
		return "", unavailable("查邮箱有没有账号填着", err)
	}
	if used {
		return "", localaccount.NewError(localaccount.CodeEmailTaken, "已经有账号填着这个邮箱")
	}
	return name, nil
}
