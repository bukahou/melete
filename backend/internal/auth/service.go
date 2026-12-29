// Package auth 是登录与会话的入口：两种登录（用户名 + 密码、第三方）核对完身份之后都在这里建会话、签访问令牌，
// 续期、登出、每个请求核对令牌也在这里。
//
// 「能不能登录」不在这里判：密码由身份内核核对（localaccount，含锁定与设备凭据），第三方由上游与内核核对。
// 会话是本应用自己的，两种账号同一套 —— 内核的会话只认用户名 + 密码的账号。
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/audit"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/session"
)

var (
	// ErrRevoked 续期令牌不能用了。重放、已登出、账号停用、改过口令 —— 对外同一个回答，⛔ 不区分。
	ErrRevoked = errors.New("会话已失效")
	// ErrInvalidToken 访问令牌不能用：签名不对、过期、已吊销。
	ErrInvalidToken = errors.New("token 无效")
	// ErrAccountUnavailable 身份核对过了，但账号不存在或已停用，不给会话。
	// 走到这里的人已经证明过自己是谁，说明白不会泄漏什么。
	ErrAccountUnavailable = errors.New("账号不可用")
)

// Pair 交给客户端的一对令牌。⛔ 令牌只在这里出现一次。
type Pair struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	AccountID    string
	Display      string
	// Device 这台设备该存的新的整段凭据；空 = 不动原来的（只有密码登录才给）
	Device localaccount.DeviceCredentials
}

// SessionStore 会话的存储（session.Store 满足）。
type SessionStore interface {
	Create(ctx context.Context, opening session.Opening) (token string, created session.Session, err error)
	Renew(ctx context.Context, token string) (next string, renewed session.Session, outcome session.RenewOutcome, err error)
	IsUsable(ctx context.Context, userID, sessionID string) (bool, error)
	Find(ctx context.Context, userID, sessionID string) (found session.Session, ok bool, err error)
	Rekey(ctx context.Context, userID, sessionID string, authenticatedAt time.Time) (token string, ok bool, err error)
	List(ctx context.Context, userID string) ([]session.Session, error)
	EndByToken(ctx context.Context, token string) error
	End(ctx context.Context, userID, sessionID string) error
	RevokeOtherSessions(ctx context.Context, userID kernel.UserID, keepSessionID string) (int, error)
}

// PasswordVerifier 核对一次密码登录（localaccount 的 SignIn 满足）。
type PasswordVerifier interface {
	WithPassword(ctx context.Context, req localaccount.PasswordSignIn) (*localaccount.Step, error)
}

// Evictor 踢掉一个人的全部会话并推吊销纪元（localaccount 的 Admin 满足）。
type Evictor interface {
	RevokeSessions(ctx context.Context, userID kernel.UserID, reason string) (int, error)
}

// Config 是 NewService 要的东西，除了 Clock 都必填。
type Config struct {
	Accounts    account.Repository
	Sessions    SessionStore
	Passwords   PasswordVerifier
	Evictor     Evictor
	Epochs      EpochReader
	Revocations RevocationChecker
	Events      audit.Observer
	// JWTSecret 访问令牌的签发与验签密钥
	JWTSecret string
	// Clock 测试用；nil = time.Now
	Clock func() time.Time
}

// Service 见包注释。
type Service struct {
	accounts  account.Repository
	sessions  SessionStore
	passwords PasswordVerifier
	evictor   Evictor
	tokens    *accessTokens
	checks    *accessChecks
	events    audit.Observer
}

// NewService 构造。
func NewService(cfg Config) (*Service, error) {
	if cfg.Accounts == nil || cfg.Sessions == nil || cfg.Passwords == nil || cfg.Evictor == nil ||
		cfg.Epochs == nil || cfg.Revocations == nil || cfg.Events == nil || cfg.JWTSecret == "" {
		return nil, errors.New("登录与会话缺少必填的依赖")
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	return &Service{
		accounts: cfg.Accounts, sessions: cfg.Sessions, passwords: cfg.Passwords, evictor: cfg.Evictor, events: cfg.Events,
		tokens: &accessTokens{secret: []byte(cfg.JWTSecret), epochs: cfg.Epochs, events: cfg.Events, now: cfg.Clock},
		checks: newAccessChecks(cfg.Revocations, cfg.Sessions, cfg.Events, cfg.Clock),
	}, nil
}

// Authenticate 核对一张访问令牌：签名、有效期、有没有被吊销。每个要登录的请求都经过它。
func (s *Service) Authenticate(ctx context.Context, raw string) (Claims, error) {
	claims, err := s.tokens.parse(raw)
	if err != nil {
		return Claims{}, err
	}
	if !s.checks.passes(ctx, claims) {
		return Claims{}, ErrInvalidToken
	}
	return claims, nil
}

// ============ 登录 ============

// PasswordLogin 一次密码登录交上来的东西。
type PasswordLogin struct {
	// Identifier 用户名或邮箱，原文
	Identifier, Password string
	// Device 这台设备存着的凭据，没有就空着
	Device               localaccount.DeviceCredentials
	DeviceInfo, ClientIP string
}

// Login 密码登录。没成功时返回身份内核的错误（带错误码），由接口层换成对外的回答。
func (s *Service) Login(ctx context.Context, in PasswordLogin) (*Pair, error) {
	watched, checked := account.WatchPassword(ctx)
	step, err := s.passwords.WithPassword(watched, localaccount.PasswordSignIn{Identifier: in.Identifier, Password: in.Password, Device: in.Device})
	if err != nil {
		return nil, err
	}
	return s.SignInAfter(ctx, step, checked, in.DeviceInfo, in.ClientIP)
}

// SignInAfter 身份内核的一条流程走完之后（密码登录、注册、找回、凭设定码设密码）登录这台设备。
//
// checked 是这条流程最后读过的那一份口令（见 account.WatchPassword）：从那之后口令换过的不算登录。
func (s *Service) SignInAfter(ctx context.Context, step *localaccount.Step, checked *account.CheckedPassword, deviceInfo, clientIP string) (*Pair, error) {
	if step.State != localaccount.StepDone || step.Done == nil {
		slog.ErrorContext(ctx, "登录之后还有待办，而现在没有做待办的页面", "state", string(step.State), "actions", step.Actions)
		return nil, localaccount.NewError(localaccount.CodeActionRequired, "登录之后还有待办")
	}
	pair, err := s.StartSession(ctx, string(step.Done.UserID), SignInFrom{
		Origin: session.Origin{AuthenticatedAt: step.Done.At}, DeviceInfo: deviceInfo, ClientIP: clientIP, password: checked,
	})
	if errors.Is(err, ErrAccountUnavailable) {
		return nil, localaccount.NewError(localaccount.CodeAccountDisabled, "账号不可用")
	}
	if err != nil {
		return nil, err
	}
	pair.Device = step.Device
	return pair, nil
}

// akashaUpstream 经 akasha 登录的，在 identities 与会话里记的上游名。
const akashaUpstream = "akasha"

// EstablishFederated 经 akasha 登录回来之后：找到或建好账号，建会话。asTicket 见 SignInFrom.AsTicket。
func (s *Service) EstablishFederated(ctx context.Context, p account.FederatedProfile, deviceInfo string, asTicket bool) (*Pair, error) {
	at := s.tokens.now()
	a, err := s.accounts.EstablishFederated(ctx, akashaUpstream, p)
	if err != nil {
		return nil, err
	}
	return s.StartSession(ctx, a.ID, SignInFrom{Origin: session.Origin{AuthenticatedAt: at, Upstream: akashaUpstream}, DeviceInfo: deviceInfo, AsTicket: asTicket})
}

// SignInFrom 这次登录的来历，记在会话里。
type SignInFrom struct {
	session.Origin
	// DeviceInfo 给本人在设备列表里辨认；ClientIP 是解析好的可信地址，空 = 不记
	DeviceInfo, ClientIP string
	// AsTicket 续期令牌要放在网址里交给网页（loginreturn.UsesTicket）：只能换一次，再来就是重放
	AsTicket bool
	// password 密码登录核对的是哪一份口令；nil = 不是密码登录
	password *account.CheckedPassword
}

// StartSession 给身份已经核对过的人建会话、签令牌。两种登录共用。
//
// 账号不存在、停用、软删都是 ErrAccountUnavailable；密码登录的，口令已经不是核对过的那一份时按口令不对处理。
//
// # 次序：读吊销纪元 → 写会话 → 再读一次账号 → 签令牌
//
// ⛔ 不能换。停用的次序是「改状态 → 踢掉已有的会话 → 推纪元」，改口令是「写新口令 → 踢掉已有的会话 → 推纪元」，与它们并行时：
//   - 对方在再读账号之前改了 → 这里读得到，收回刚写的会话，不签；
//   - 在那之后才改 → 会话已经写进去了，会被它踢掉；令牌按写会话之前读的纪元签，早于它推出来的，同样失效。
func (s *Service) StartSession(ctx context.Context, accountID string, from SignInFrom) (*Pair, error) {
	epochs := s.tokens.loadEpochs(ctx, accountID)
	refresh, started, err := s.sessions.Create(ctx, session.Opening{
		UserID: accountID, Origin: from.Origin, DeviceInfo: clipDeviceInfo(from.DeviceInfo), ClientIP: from.ClientIP, AsTicket: from.AsTicket,
	})
	if err != nil {
		return nil, err
	}
	pair, err := s.finishSignIn(ctx, accountID, from.password, refresh, started.ID, epochs)
	if err != nil {
		s.discard(ctx, accountID, started.ID) // 没有人拿到过这条会话的令牌，不留着
		return nil, err
	}
	return pair, nil
}

// clipDeviceInfo 客户端报的设备名太长时截断：它只给人辨认，⛔ 不能让登录因为它存不下而失败（列宽 255 个字符）。
func clipDeviceInfo(text string) string {
	const longest = 255
	if runes := []rune(text); len(runes) > longest {
		return string(runes[:longest])
	}
	return text
}

func (s *Service) finishSignIn(ctx context.Context, accountID string, checked *account.CheckedPassword, refresh, sessionID string, epochs signingEpochs) (*Pair, error) {
	a, err := s.accounts.FindByID(ctx, accountID)
	if err != nil && !errors.Is(err, account.ErrNotFound) {
		return nil, fmt.Errorf("建会话后读账号: %w", err)
	}
	if !a.CanLogin() {
		return nil, ErrAccountUnavailable
	}
	if checked != nil && !checked.IsCurrent(a) {
		s.events(ctx, audit.Event{Kind: audit.PasswordStaleCredentialRejected, UserID: kernel.UserID(accountID), Reason: "session_start"})
		return nil, localaccount.NewError(localaccount.CodeInvalidCredentials, "核对之后口令换掉了")
	}
	pair, err := s.pairOf(a, refresh, sessionID, epochs)
	if err != nil {
		return nil, err
	}
	// 登录时间只给人看：⚠️ 失败只留痕，⛔ 不让登录失败
	if err := s.accounts.TouchLogin(ctx, accountID); err != nil {
		slog.WarnContext(ctx, "记录登录时间失败", "err", err)
	}
	return pair, nil
}

func (s *Service) pairOf(a *account.Account, refresh, sessionID string, epochs signingEpochs) (*Pair, error) {
	access, err := s.tokens.sign(a.ID, sessionID, epochs)
	if err != nil {
		return nil, err
	}
	return &Pair{AccessToken: access, RefreshToken: refresh, ExpiresIn: int(AccessTTL.Seconds()), AccountID: a.ID, Display: a.DisplayName()}, nil
}

// settleTimeout 请求已经结束之后，收尾（收回会话、踢人）最多再用多久。
const settleTimeout = 5 * time.Second

// discard 收回一条没有人持有的会话。⭐ 不随请求取消：调用方走了，清理也得做完；失败只留痕。
func (s *Service) discard(ctx context.Context, accountID, sessionID string) {
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	if err := s.sessions.End(settleCtx, accountID, sessionID); err != nil {
		slog.WarnContext(ctx, "收回没有人持有的会话失败", "session_id", sessionID, "err", err)
	}
}
