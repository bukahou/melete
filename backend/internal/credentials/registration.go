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
	Username, Email, Code, Password string
	// Name 显示的名字；空 = 用用户名
	Name   string
	Device Device
}

// SendRegistrationCode 注册的第一步：往邮箱寄验证码。邮箱已经有账号时照样成功，改为给那个邮箱的主人寄一封提醒 ——
// 发请求的人看不出这个邮箱注册过。
func (s *Service) SendRegistrationCode(ctx context.Context, username, email string) error {
	if err := s.registrationOpen(); err != nil {
		return err
	}
	if !s.mail {
		return localaccount.NewError(localaccount.CodeDeliveryUnavailable, "没有配置发信")
	}
	if err := s.usernameFree(ctx, username); err != nil {
		return err
	}
	return s.kernel.Registration.Start(ctx, localaccount.RegistrationStart{Username: username, Email: email})
}

// Register 注册的第二步：验码、建号、设密码，接着登录这台设备。
func (s *Service) Register(ctx context.Context, in Registration) (PasswordSet, error) {
	if err := s.registrationOpen(); err != nil {
		return PasswordSet{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name != "" {
		if err := checkName(name); err != nil {
			return PasswordSet{}, err
		}
	}
	if err := s.usernameFree(ctx, in.Username); err != nil {
		return PasswordSet{}, err
	}
	watched, checked := account.WatchPassword(ctx)
	registered, err := s.kernel.Registration.Complete(watched, localaccount.Registration{
		Username: in.Username, Email: in.Email, Code: in.Code, Password: in.Password, Name: name, Device: in.Device.Credential,
	})
	if err != nil {
		if registered != nil && s.passwordWritten(ctx, registered) {
			return PasswordSet{}, nil // 账号与密码都有了，只差登录
		}
		return PasswordSet{}, err
	}
	return s.signInWithNewPassword(ctx, registered.Step, checked, in.Device), nil
}

// passwordWritten 账号建好了、之后某一步出了错：密码写进去没有。没写进去的，本人自己补不上
// （找回只给有密码的账号，再注册一次会说用户名被占），要管理员发设定码。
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

// CheckNewAccount 管理员替别人建号之前：用户名能不能用，名字合不合规则（空 = 不另起）。与自己注册同一套。
func (s *Service) CheckNewAccount(ctx context.Context, username, name string) error {
	if name != "" {
		if err := checkName(name); err != nil {
			return err
		}
	}
	return s.usernameFree(ctx, username)
}

// usernameFree 用户名能不能用：先看写法，再对两种账号查重（内核看不见第三方账号，见 account.LocalStore.UsernameTaken）。
//
// 写法在这里先按公开的那条规则核对（见 Rules），内核随后还会按它自己的查长度。全角字母在这里就拒绝：
// 内核会把它换成半角，而换完的名字这里没有查过重。
func (s *Service) usernameFree(ctx context.Context, username string) error {
	username = strings.TrimSpace(username)
	if !usernameForm.MatchString(username) {
		return localaccount.NewError(localaccount.CodeInvalidUsername, "用户名里有不能用的字符")
	}
	taken, err := s.local.UsernameTaken(ctx, username)
	if err != nil {
		return unavailable("查用户名有没有人用", err)
	}
	if taken {
		return localaccount.NewError(localaccount.CodeUsernameTaken, "用户名已被占用")
	}
	return nil
}
