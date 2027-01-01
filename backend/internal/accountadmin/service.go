// Package accountadmin 管理员管邮箱 + 密码的账号：建号、发设定码（重置密码）、解开登录锁定、看发信好不好。
//
// 管理员不经手密码：设定码由他转交、或寄到本人的邮箱，由本人凭「邮箱 + 码」自己设。
//
// ⭐ 登录只认验证过的邮箱。邮箱没确认过是本人的账号，码只能寄过去（本人凭寄到的码设好密码，邮箱就算验证过），
// ⛔ 不交回给管理员：交回来的话，本人设好密码也登录不了（setupCodeRoute）。
//
// ⭐ 拿到设定码的人就能登录那个账号，所以动手之前比别的管理操作多两道：
//   - 动手的人不久前认证过（他的登录被偷走时，光有令牌做不了）；
//   - 自己、别的 admin、第三方账号、停用的账号都发不了（SetupCodeBlock）。
//
// ⛔ 码只在返回值里出现一次，不进日志。每个动作由身份内核的事件记下是谁做的（localaccount.WithActor）。
package accountadmin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/access"
	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/letters"
	"github.com/bukahou/melete/backend/internal/maillog"
	"github.com/bukahou/melete/backend/internal/session"
	"github.com/bukahou/melete/backend/internal/userid"
)

// Kernel 身份内核管理面里用到的几样（localaccount.AdminOperations 满足）。它不核对「谁能调」。
type Kernel interface {
	CreateAccount(ctx context.Context, req localaccount.AdminCreate) (kernel.UserID, error)
	IssueSetupCode(ctx context.Context, req localaccount.SetupRequest) (*localaccount.SetupCode, error)
	Unlock(ctx context.Context, id localaccount.Identifier) error
	RevokeSessions(ctx context.Context, userID kernel.UserID, reason string) (int, error)
}

// Directory 谁是 admin、有哪些用户（access.Service 满足）。
type Directory interface {
	RequireAdmin(ctx context.Context, actorID userid.UserID) error
	FindUser(ctx context.Context, userID userid.UserID) (access.User, error)
}

// SelfService 与账号自己能做的事共用的两条规则（credentials.Service 满足）。
type SelfService interface {
	RequireRecent(ctx context.Context, who credentials.Caller) error
	CheckNewAccount(ctx context.Context, name, email string) (tidiedName string, err error)
}

// SessionList 一个人登着哪些设备（session.Store 满足）。
type SessionList interface {
	List(ctx context.Context, userID string) ([]session.Session, error)
}

// MailRecords 寄信的记录（maillog.Store 满足）。
type MailRecords interface {
	Report(ctx context.Context) (maillog.Report, error)
}

// Config 都必填，除了 Clock。
type Config struct {
	Kernel   Kernel
	Users    Directory
	Self     SelfService
	Sessions SessionList
	// Counters 登录失败的计数；LoginCounters 身份内核用的那一份存储，清零时经它；Rules 算不算锁着只问它
	Counters      CounterReader
	LoginCounters localaccount.CounterStore
	Rules         localaccount.ThrottleRules
	Mail          MailRecords
	// MailConfigured 发信配了没有
	MailConfigured bool
	// SiteURL 网站的地址，不带末尾的 /
	SiteURL string
	Log     *slog.Logger
	// Clock 测试用；nil = time.Now
	Clock func() time.Time
}

// Service 见包注释。
type Service struct {
	Config
}

// NewService 构造。
func NewService(cfg Config) (*Service, error) {
	if cfg.Kernel == nil || cfg.Users == nil || cfg.Self == nil || cfg.Sessions == nil || cfg.Counters == nil ||
		cfg.LoginCounters == nil || cfg.Mail == nil || cfg.SiteURL == "" || cfg.Log == nil {
		return nil, errors.New("管理员的账号操作缺少必填的依赖")
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	return &Service{cfg}, nil
}

// requireRecentAdmin 动手的人是 admin，而且不久前认证过。⛔ 次序不能换：不是 admin 的人只该看到「没有这个接口」。
func (s *Service) requireRecentAdmin(ctx context.Context, operator credentials.Caller) error {
	if err := s.Users.RequireAdmin(ctx, userid.UserID(operator.UserID)); err != nil {
		return err
	}
	return s.Self.RequireRecent(ctx, operator)
}

// ============ 看一个用户 ============

// SetupCodeBlock 为什么不能给这个账号发设定码；空 = 能发。
type SetupCodeBlock string

const (
	BlockedSelf       SetupCodeBlock = "self"        // 自己的密码在「我的」里改
	BlockedAdmin      SetupCodeBlock = "admin"       // 能重置一个 admin，就等于能变成他
	BlockedThirdParty SetupCodeBlock = "third_party" // 没有密码
	BlockedDisabled   SetupCodeBlock = "disabled"    // 发了也登不进
	BlockedNoEmail    SetupCodeBlock = "no_email"    // 登录只认邮箱，设好密码也登不进
	// BlockedEmailUnverified 邮箱没验证过，寄过去也不行：设过密码的，重置的码内核只寄到验证过的地址；或这个环境不寄信
	BlockedEmailUnverified SetupCodeBlock = "email_unverified"
)

// AllSetupCodeBlocks 全部取值，契约里列着同一份。
func AllSetupCodeBlocks() []SetupCodeBlock {
	return []SetupCodeBlock{BlockedSelf, BlockedAdmin, BlockedThirdParty, BlockedDisabled, BlockedNoEmail, BlockedEmailUnverified}
}

// SetupCodeRoute 给一个账号发设定码，码能怎么交到本人手里；两样都不行时 Blocked 说为什么。
type SetupCodeRoute struct {
	Blocked SetupCodeBlock
	// CanReturn 交回给管理员转交；CanSend 寄到账号的邮箱
	CanReturn, CanSend bool
}

// setupCodeRoute 只在这里判断：发之前拦，显示时也按它。
func (s *Service) setupCodeRoute(operator string, target access.User) SetupCodeRoute {
	verified := target.SignIn.EmailVerified
	switch {
	case string(target.ID) == operator:
		return SetupCodeRoute{Blocked: BlockedSelf}
	case target.Tier == access.TierAdmin:
		return SetupCodeRoute{Blocked: BlockedAdmin}
	case target.SignIn.Kind != account.KindLocal:
		return SetupCodeRoute{Blocked: BlockedThirdParty}
	case !target.SignIn.Active:
		return SetupCodeRoute{Blocked: BlockedDisabled}
	case target.Email == "":
		return SetupCodeRoute{Blocked: BlockedNoEmail}
	case !verified && (target.SignIn.PasswordSet || !s.MailConfigured):
		return SetupCodeRoute{Blocked: BlockedEmailUnverified}
	default:
		return SetupCodeRoute{CanReturn: verified, CanSend: s.MailConfigured}
	}
}

// CodeEmailUnverified 邮箱没确认过是本人的，设定码不能这样交。内核没有这条规则，码是本应用的。
const CodeEmailUnverified localaccount.Code = "email_unverified"

var errEmailUnverified = localaccount.NewError(CodeEmailUnverified, "邮箱没确认过是本人的，设定码只能寄过去")

var errNoMail = localaccount.NewError(localaccount.CodeDeliveryUnavailable, "没有配置发信")

// refusal 要这样发时为什么不行；nil = 行。
func (r SetupCodeRoute) refusal(send bool) error {
	switch {
	case r.Blocked == BlockedDisabled:
		return localaccount.NewError(localaccount.CodeAccountDisabled, "账号已停用")
	case r.Blocked == BlockedEmailUnverified:
		return errEmailUnverified
	case r.Blocked != "":
		return localaccount.NewError(localaccount.CodeMethodNotAllowed, "不能给这个账号发设定码: "+string(r.Blocked))
	case send && !r.CanSend:
		return errNoMail
	case !send && !r.CanReturn:
		return errEmailUnverified
	default:
		return nil
	}
}

// UserDetail 管理页上的一个人。
type UserDetail struct {
	User           access.User
	ActiveSessions int
	SetupCode      SetupCodeRoute
	// Lockout nil = 没锁着
	Lockout *Lockout
}

// InspectUser 见 UserDetail。
func (s *Service) InspectUser(ctx context.Context, operator credentials.Caller, target userid.UserID) (UserDetail, error) {
	if err := s.Users.RequireAdmin(ctx, userid.UserID(operator.UserID)); err != nil {
		return UserDetail{}, err
	}
	user, err := s.Users.FindUser(ctx, target)
	if err != nil {
		return UserDetail{}, err
	}
	sessions, err := s.Sessions.List(ctx, string(target))
	if err != nil {
		return UserDetail{}, err
	}
	out := UserDetail{User: user, ActiveSessions: len(sessions), SetupCode: s.setupCodeRoute(operator.UserID, user)}
	held, err := s.heldCounters(ctx, target)
	if err != nil {
		return UserDetail{}, err
	}
	for _, h := range held {
		out.Lockout = h.lockout.merge(out.Lockout)
	}
	return out, nil
}

// ============ 建号、发设定码 ============

// NewAccount 管理员新建的账号。
type NewAccount struct {
	Name, Email string
	// EmailVerified 管理员确认过这个邮箱属于本人；没确认过的，设定码只能寄过去
	EmailVerified bool
	// SendByEmail 设定码寄到这个邮箱，不交回来
	SendByEmail bool
}

// SetupCode 一次性的设定码。
type SetupCode struct {
	// Email 本人设密码时要填的邮箱；寄出去的就是寄到了那里
	Email    string
	ValidFor time.Duration
	// Code、SetupURL 要一起告诉本人的两样；寄出去的是空的：⛔ 码只在信里
	Code, SetupURL string
}

// Sent 码寄出去了，没有交回来。
func (c SetupCode) Sent() bool { return c.Code == "" }

// AccountCreated 建好的账号。
type AccountCreated struct {
	User access.User
	// SetupCode nil = 账号建好了，但码没发出来，要再发一次
	SetupCode *SetupCode
}

// CreateAccount 建一个邮箱 + 密码的账号，并发出它的设定码。码没法交到本人手里的，先拒绝，不留下一个登录不了的账号。
func (s *Service) CreateAccount(ctx context.Context, operator credentials.Caller, in NewAccount) (AccountCreated, error) {
	if err := s.requireRecentAdmin(ctx, operator); err != nil {
		return AccountCreated{}, err
	}
	in.Email = strings.TrimSpace(in.Email)
	name, err := s.Self.CheckNewAccount(ctx, in.Name, in.Email)
	if err != nil {
		return AccountCreated{}, err
	}
	if err := (SetupCodeRoute{CanReturn: in.EmailVerified, CanSend: s.MailConfigured}).refusal(in.SendByEmail); err != nil {
		return AccountCreated{}, err
	}
	// 从这里起不随请求取消：管理员这时关掉页面，也不留下一个建了一半的账号
	ctx, cancel := s.asOperator(ctx, operator)
	defer cancel()
	id, err := s.Kernel.CreateAccount(ctx, localaccount.AdminCreate{Email: in.Email, EmailVerified: in.EmailVerified, Name: name})
	if err != nil {
		return AccountCreated{}, err
	}
	user, err := s.Users.FindUser(ctx, userid.UserID(id))
	if err != nil {
		return AccountCreated{}, fmt.Errorf("读刚建好的账号: %w", err)
	}
	out := AccountCreated{User: user}
	// 码没发出来不算建号失败：账号已经在了，说成失败的话，会有人用同一个邮箱再建一次
	if issued, err := s.issue(ctx, user, SetupCodeRequest{SendByEmail: in.SendByEmail}); err != nil {
		s.Log.WarnContext(ctx, "账号建好了，但设定码没发出来，要再发一次", "user_id", string(id), "err", err)
	} else {
		out.SetupCode = &issued.SetupCode
	}
	return out, nil
}

// SetupCodeIssued 发出去的设定码。
type SetupCodeIssued struct {
	SetupCode
	// SignedOut 选了「怀疑密码被别人知道了」时踢掉的设备；没选是 nil
	SignedOut *SignedOut
}

// SignedOut 踢掉了几台；Complete false = 可能还有没踢掉的。
type SignedOut struct {
	Devices  int
	Complete bool
}

// SetupCodeRequest 怎么发。
type SetupCodeRequest struct {
	// SuspectedCompromise 怀疑密码被别人知道了：现在的密码马上作废，全部设备退出。不选的话，现在的密码在码被用掉之前仍然有效 ——
	// 知道它的人自己改一次密码，这个码就用不了了
	SuspectedCompromise bool
	// SendByEmail 寄到账号的邮箱，不交回来
	SendByEmail bool
}

// IssueSetupCode 给一个账号发设定码；设过密码的就是重置。之前发过、还没用的作废。
func (s *Service) IssueSetupCode(ctx context.Context, operator credentials.Caller, target userid.UserID, how SetupCodeRequest) (SetupCodeIssued, error) {
	if err := s.requireRecentAdmin(ctx, operator); err != nil {
		return SetupCodeIssued{}, err
	}
	user, err := s.Users.FindUser(ctx, target)
	if err != nil {
		return SetupCodeIssued{}, err
	}
	if err := s.setupCodeRoute(operator.UserID, user).refusal(how.SendByEmail); err != nil {
		return SetupCodeIssued{}, err
	}
	ctx, cancel := s.asOperator(ctx, operator)
	defer cancel()
	return s.issue(ctx, user, how)
}

func (s *Service) issue(ctx context.Context, user access.User, how SetupCodeRequest) (SetupCodeIssued, error) {
	req := localaccount.SetupRequest{
		UserID: kernel.UserID(user.ID), Reason: localaccount.SetupInvite, // 设过密码的，内核按重置处理
		Delivery: localaccount.SetupReturn, RevokeNow: how.SuspectedCompromise,
	}
	if how.SendByEmail {
		req.Delivery = localaccount.SetupSend
	}
	code, err := s.Kernel.IssueSetupCode(ctx, req)
	if err != nil {
		return SetupCodeIssued{}, err
	}
	out := SetupCodeIssued{SetupCode: SetupCode{Email: code.Identifier, ValidFor: code.ExpiresAt.Sub(s.Clock())}}
	if !how.SendByEmail {
		out.Code, out.SetupURL = letters.SpacedCode(code.Code), letters.SetupURL(s.SiteURL)
	}
	if how.SuspectedCompromise {
		// 内核已经踢过一遍，但没踢成时只发事件、不报错。再踢一次（没有副作用），才说得准是不是真的都退出了
		more, err := s.Kernel.RevokeSessions(ctx, kernel.UserID(user.ID), "setup_revoke_now")
		if err != nil {
			s.Log.ErrorContext(ctx, "旧密码作废了，但没能踢掉全部设备，它们仍然有效", "user_id", string(user.ID), "err", err)
		}
		out.SignedOut = &SignedOut{Devices: code.RevokedSessions + more, Complete: err == nil}
	}
	return out, nil
}

// operationTimeout 一个管理动作开始写之后，最多再用多久。
const operationTimeout = 10 * time.Second

// asOperator 之后的事记在 operator 名下，而且不随请求取消。
func (s *Service) asOperator(ctx context.Context, operator credentials.Caller) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(localaccount.WithActor(ctx, kernel.UserID(operator.UserID))), operationTimeout)
}

// ============ 发信 ============

// MailReport 近几天寄信的情况；Configured false = 这个环境不寄信，其余都是零值。
type MailReport struct {
	Configured bool
	maillog.Report
}

// MailReport 见 MailReport。
func (s *Service) MailReport(ctx context.Context, operator credentials.Caller) (MailReport, error) {
	if err := s.Users.RequireAdmin(ctx, userid.UserID(operator.UserID)); err != nil {
		return MailReport{}, err
	}
	if !s.MailConfigured {
		return MailReport{}, nil
	}
	report, err := s.Mail.Report(ctx)
	return MailReport{Configured: true, Report: report}, err
}
