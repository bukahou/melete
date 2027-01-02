package credentials

import (
	"context"
	"errors"
	"slices"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/account"
)

// ============ 规则：页面照着提示，⛔ 不在前端另写一份 ============

const (
	// 用户名的旧规则，只给还照它核对输入的旧客户端看，⛔ 这边不再按它核对。
	// 照它填的一定合名字的规则（profile_test.go），所以旧客户端拦下的只会多、不会少
	legacyUsernameMinLength = 3
	legacyUsernameMaxLength = 32
	legacyUsernamePattern   = `^[A-Za-z0-9_.-]+$`
	// emailCodeDigits 内核的邮箱验证码固定是 6 位数字，策略里没有这一项
	emailCodeDigits = 6
	// recoveryLinkTTL 找回信里的链接固定 24 小时有效，策略里也没有这一项；与信里写的时长核对的测试见 cmd/melete-api 的找回
	recoveryLinkTTL = 24 * time.Hour
)

// Rules 注册、设密码的页面要的规则，取自生效的策略。
type Rules struct {
	RegistrationOpen, MailAvailable bool
	// SignInIdentifiers 登录时能填什么
	SignInIdentifiers                                []string
	LegacyUsernameMinLength, LegacyUsernameMaxLength int
	LegacyUsernamePattern                            string
	PasswordMinLength, PasswordMaxLength             int
	// PasswordRejects 长度之外还不收哪几种新密码，按给人看的次序
	PasswordRejects              []string
	NameMinLength, NameMaxLength int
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
	identifiers := make([]string, len(p.Identifiers))
	for i, kind := range p.Identifiers {
		identifiers[i] = string(kind)
	}
	slices.Sort(identifiers)
	return Rules{
		RegistrationOpen: p.Registration == localaccount.RegistrationOpen, MailAvailable: s.mail, SignInIdentifiers: identifiers,
		LegacyUsernameMinLength: legacyUsernameMinLength, LegacyUsernameMaxLength: legacyUsernameMaxLength, LegacyUsernamePattern: legacyUsernamePattern,
		PasswordMinLength: p.Password.MinLength, PasswordMaxLength: p.Password.MaxLength, PasswordRejects: passwordRejects(p.Password), NameMinLength: nameMinLength, NameMaxLength: nameMaxLength,
		CodeLength: emailCodeDigits, CodeTTL: p.Codes.TTL, ResendAfter: p.Send.PerAddress.Cooldown,
		LinkTTL: recoveryLinkTTL, SetupCodeTTL: p.Codes.SetupTTL, ReauthWindow: p.ReauthWindow,
	}
}

// passwordRejects 页面在输入框旁列出来的规则。提交之后才说得清的（有不能用的字符、和现在的一样）不列。
func passwordRejects(p localaccount.PasswordPolicy) []string {
	var kinds []string
	if !p.AllowCommonPasswords {
		kinds = append(kinds, localaccount.ProblemCommon)
	}
	kinds = append(kinds, localaccount.ProblemSameAsIdentifier)
	if p.Breach != nil && p.RejectBreached {
		kinds = append(kinds, localaccount.ProblemBreached)
	}
	return kinds
}

// ============ 我的账号 ============

// Overview 一个账号怎么登录、能改什么。
type Overview struct {
	// ThirdParty 第三方登录的账号；Provider 是哪一家，如 google
	ThirdParty bool
	Provider   string
	Name       string
	// Username、Email、EmailVerified 只有邮箱 + 密码的账号才有。Username 是内部的唯一值，只给还在读它的旧客户端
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
	out.CanChangePassword, out.CanChangeEmail, out.CanRename = able && s.mail, s.mail && !emailSettled(user), true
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

// Rename 改名字，返回存下来的样子。只有邮箱 + 密码的账号能改：第三方账号的名字每次登录都照上游的刷新。
func (s *Service) Rename(ctx context.Context, who Caller, name string) (string, error) {
	if _, err := s.localUser(ctx, who.UserID); err != nil {
		return "", err
	}
	name, err := tidyName(name)
	if err != nil {
		return "", err
	}
	return name, s.kernel.Identifiers.UpdateProfile(ctx, kernel.UserID(who.UserID), localaccount.ProfileUpdate{Name: &name})
}
