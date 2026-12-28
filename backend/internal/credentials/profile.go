package credentials

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/account"
)

// ============ 规则：页面照着提示，⛔ 不在前端另写一份 ============

const (
	// usernamePattern 用户名能用哪些字符。大写也收：存的时候转成小写。
	// ⚠️ 内核只执行这条规则、不给出它的写法；与内核逐个字符核对的测试见 profile_test.go
	usernamePattern = `^[A-Za-z0-9_.-]+$`
	// emailCodeDigits 内核的邮箱验证码固定是 6 位数字，策略里没有这一项
	emailCodeDigits = 6
	// recoveryLinkTTL 找回信里的链接固定 24 小时有效，策略里也没有这一项；与信里写的时长核对的测试见 cmd/melete-api 的找回
	recoveryLinkTTL = 24 * time.Hour
	// nameMaxLength 名字最多几个字
	nameMaxLength = 32
)

var usernameForm = regexp.MustCompile(usernamePattern)

// Rules 注册、设密码的页面要的规则，取自生效的策略。
type Rules struct {
	RegistrationOpen, MailAvailable      bool
	UsernameMinLength, UsernameMaxLength int
	UsernamePattern                      string
	PasswordMinLength, PasswordMaxLength int
	NameMaxLength                        int
	// CodeLength 邮箱验证码几位数字，CodeTTL 多久过期，ResendAfter 隔多久才能重新寄
	CodeLength           int
	CodeTTL, ResendAfter time.Duration
	// LinkTTL 找回信里的链接多久过期，SetupCodeTTL 管理员给的设定码多久过期
	LinkTTL, SetupCodeTTL time.Duration
	// ReauthWindow 确认过本人之后多久之内不用再确认
	ReauthWindow time.Duration
}

// Rules 见 Rules。
func (s *Service) Rules() Rules {
	p := s.kernel.Policy()
	return Rules{
		RegistrationOpen: p.Registration == localaccount.RegistrationOpen, MailAvailable: s.mail,
		UsernameMinLength: p.Username.MinLength, UsernameMaxLength: p.Username.MaxLength, UsernamePattern: usernamePattern,
		PasswordMinLength: p.Password.MinLength, PasswordMaxLength: p.Password.MaxLength, NameMaxLength: nameMaxLength,
		CodeLength: emailCodeDigits, CodeTTL: p.Codes.TTL, ResendAfter: p.Send.PerAddress.Cooldown,
		LinkTTL: recoveryLinkTTL, SetupCodeTTL: p.Codes.SetupTTL, ReauthWindow: p.ReauthWindow,
	}
}

// ============ 我的账号 ============

// Overview 一个账号怎么登录、能改什么。
type Overview struct {
	// ThirdParty 第三方登录的账号；Provider 是哪一家，如 google
	ThirdParty bool
	Provider   string
	Name       string
	// Username、Email、EmailVerified 只有用户名 + 密码的账号才有
	Username, Email                              string
	EmailVerified                                bool
	CanChangePassword, CanChangeEmail, CanRename bool
	// RecentFor 还有多久不用再确认是本人；0 = 现在就要
	RecentFor time.Duration
}

// Overview 登录着的人自己的账号。
func (s *Service) Overview(ctx context.Context, who Caller) (Overview, error) {
	at, err := s.authenticatedAt(ctx, who)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{RecentFor: s.recentFor(at)}
	user, err := s.local.GetLocalUser(ctx, kernel.UserID(who.UserID))
	if err != nil {
		return Overview{}, unavailable("读账号", err)
	}
	if user == nil {
		return s.thirdPartyOverview(ctx, who.UserID, out)
	}
	able, err := s.canChangePassword(ctx, user)
	if err != nil {
		return Overview{}, err
	}
	out.Name, out.Username, out.Email, out.EmailVerified = user.Name, user.Username, user.Email, user.EmailVerified
	out.CanChangePassword, out.CanChangeEmail, out.CanRename = able && s.mail, s.mail, true
	return out, nil
}

func (s *Service) thirdPartyOverview(ctx context.Context, userID string, out Overview) (Overview, error) {
	a, err := s.accounts.FindByID(ctx, userID)
	if errors.Is(err, account.ErrNotFound) {
		return Overview{}, localaccount.NewError(localaccount.CodeUserNotFound, "账号不在了")
	}
	if err != nil {
		return Overview{}, unavailable("读账号", err)
	}
	if out.Provider, err = s.accounts.UpstreamOf(ctx, userID); err != nil {
		return Overview{}, unavailable("读账号的上游", err)
	}
	out.ThirdParty, out.Name = true, a.DisplayName()
	return out, nil
}

// Rename 改名字，返回存下来的样子。只有用户名 + 密码的账号能改：第三方账号的名字每次登录都照上游的刷新。
func (s *Service) Rename(ctx context.Context, who Caller, name string) (string, error) {
	if _, err := s.localUser(ctx, who.UserID); err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	if err := checkName(name); err != nil {
		return "", err
	}
	return name, s.kernel.Identifiers.UpdateProfile(ctx, kernel.UserID(who.UserID), localaccount.ProfileUpdate{Name: &name})
}

// checkName 1 到 32 个字，不能有换行、控制字符与改变文字方向的字符：它显示在别的文字旁边，会把那一行弄乱。
func checkName(name string) error {
	if n := utf8.RuneCountInString(name); n < 1 || n > nameMaxLength || !utf8.ValidString(name) || strings.ContainsFunc(name, breaksLayout) {
		return ErrInvalidName
	}
	return nil
}

// ErrInvalidName 名字不合规则。
var ErrInvalidName = localaccount.NewError(localaccount.CodeInvalidRequest, "名字不合规则")

func breaksLayout(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control)
}
