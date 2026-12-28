// Package credentials 用户名 + 密码账号自己能做的事：注册、找回、凭设定码设密码、改密码、换邮箱、确认是本人、改名字。
//
// 规则（验证码、谁算本人、口令合不合格、通知谁、踢掉哪些登录）都在身份内核；这里做它明说归应用的几件事：
// 用户名对两种账号查重、挡住第三方账号、验证码寄到哪、认证时刻存在哪，以及做完之后这台设备的登录。
package credentials

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/session"
)

// LocalAccounts 用户名 + 密码账号的存储（account.LocalStore 满足）。第三方账号它看不见，只有 UsernameTaken 两种都查。
type LocalAccounts interface {
	localaccount.UserReader
	LoadPassword(ctx context.Context, id kernel.UserID) (localaccount.PasswordRecord, error)
	UsernameTaken(ctx context.Context, username string) (bool, error)
}

// SignIns 登录与会话（auth.Service 满足）。
type SignIns interface {
	SignInAfter(ctx context.Context, step *localaccount.Step, checked *account.CheckedPassword, deviceInfo, clientIP string) (*auth.Pair, error)
	Reissue(ctx context.Context, userID, sessionID string, authenticatedAt, notBefore time.Time) (*auth.Pair, error)
	CurrentSession(ctx context.Context, userID, sessionID string) (current session.Session, live bool, err error)
}

var _ SignIns = (*auth.Service)(nil)

// Config 都必填，除了 Clock。
type Config struct {
	Kernel   *localaccount.Accounts
	Local    LocalAccounts
	Accounts account.Repository
	SignIns  SignIns
	// MailAvailable 发信配了没有
	MailAvailable bool
	// Clock 测试用；nil = time.Now
	Clock func() time.Time
}

// Service 见包注释。没做成时都返回身份内核的错误（带错误码），由接口层换成对外的回答。
type Service struct {
	kernel   *localaccount.Accounts
	local    LocalAccounts
	accounts account.Repository
	signIns  SignIns
	mail     bool
	now      func() time.Time
}

// NewService 构造。
func NewService(cfg Config) (*Service, error) {
	if cfg.Kernel == nil || cfg.Local == nil || cfg.Accounts == nil || cfg.SignIns == nil {
		return nil, errors.New("账号的自助流程缺少必填的依赖")
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	return &Service{kernel: cfg.Kernel, local: cfg.Local, accounts: cfg.Accounts, signIns: cfg.SignIns, mail: cfg.MailAvailable, now: cfg.Clock}, nil
}

// Device 发请求的这台设备。
type Device struct {
	// Credential 它存着的凭据，没有就空着；Info 给本人辨认；ClientIP 解析好的可信地址
	Credential     localaccount.DeviceCredentials
	Info, ClientIP string
}

// Caller 登录着的人与他正在用的这条会话，都取自访问令牌，⛔ 不收请求里另报的。
type Caller struct{ UserID, SessionID string }

// PasswordSet 注册好、或凭验证码、链接、设定码设好密码之后的结果。
type PasswordSet struct {
	// Session 这台设备的登录；nil = 密码已经设好，只是没登录上，要用新密码登录
	Session *auth.Pair
	// Breached 这个密码在别处泄露过：照样设好了，提醒本人换一个
	Breached bool
}

// signInWithNewPassword 密码刚设好之后登录这台设备。没登录上不算失败：密码已经设好、验证码也用掉了，
// 说成失败的话，人会拿同一个验证码再试一遍。
func (s *Service) signInWithNewPassword(ctx context.Context, step *localaccount.Step, checked *account.CheckedPassword, device Device) PasswordSet {
	out := PasswordSet{Breached: breached(step.Advice)}
	pair, err := s.signIns.SignInAfter(ctx, step, checked, device.Info, device.ClientIP)
	if err != nil {
		slog.WarnContext(ctx, "密码已经设好，但这台设备没登录上，要用新密码登录", "err", err)
		return out
	}
	out.Session = pair
	return out
}

func breached(advice *localaccount.PasswordAdvice) bool { return advice != nil && advice.Breached }

// localUser 登录着的人的账号；第三方账号没有密码、邮箱是上游的，直接说不能这样做。
func (s *Service) localUser(ctx context.Context, userID string) (*kernel.User, error) {
	user, err := s.local.GetLocalUser(ctx, kernel.UserID(userID))
	if err != nil {
		return nil, unavailable("读账号", err)
	}
	if user == nil {
		return nil, localaccount.NewError(localaccount.CodeMethodNotAllowed, "不是用户名 + 密码的账号")
	}
	return user, nil
}

// unavailable 查不了库：对外说暂时不可用，原来的错误进日志。
func unavailable(doing string, err error) error {
	return fmt.Errorf("%s: %w: %w", doing, localaccount.NewError(localaccount.CodeLookupUnavailable, "暂时查不了"), err)
}
