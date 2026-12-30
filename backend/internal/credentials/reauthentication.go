package credentials

import (
	"context"
	"errors"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/auth"
)

// 「这条会话不久前认证过」：做要紧的事（验证邮箱、管理员的写操作）之前要。登录被人偷走时，光有令牌做不了这些。
// 认证时刻记在服务端的会话行里（登录、确认本人时写），⛔ 不听客户端说。

// ReauthRequired 要先确认是本人，与怎么确认。
type ReauthRequired struct {
	// ThirdParty 第三方账号没有密码：再走一次第三方登录
	ThirdParty bool
}

func (*ReauthRequired) Error() string { return "要先确认是本人" }

func (*ReauthRequired) Unwrap() error {
	return localaccount.NewError(localaccount.CodeReauthRequired, "这条会话不是不久前认证的")
}

// RequireRecent 这条会话不久前认证过没有；没有的返回 *ReauthRequired。两种账号都行。
func (s *Service) RequireRecent(ctx context.Context, who Caller) error {
	at, err := s.authenticatedAt(ctx, who)
	if err != nil {
		return err
	}
	if s.recentFor(at) > 0 {
		return nil
	}
	user, err := s.local.GetLocalUser(ctx, kernel.UserID(who.UserID))
	if err != nil {
		return unavailable("读账号", err)
	}
	return &ReauthRequired{ThirdParty: user == nil}
}

// ErrSignedOut 手里这条会话已经在别处结束了：要重新登录。
var ErrSignedOut = errors.New("这条会话已经结束")

// Reauthenticated 确认过是本人之后的结果。
type Reauthenticated struct {
	// Session 这台设备换的新令牌，旧的不能再用
	Session *auth.Pair
	// ValidFor 多久之内不用再确认
	ValidFor time.Duration
}

// Reauthenticate 已经登录的人再交一次密码，确认是本人。
//
// ⭐ 每次都真的核对：交给内核的「现在的认证结果」只填是谁、不填时刻 —— 填了的话，登录还新时内核直接算完成，填错密码也成功。
func (s *Service) Reauthenticate(ctx context.Context, who Caller, password string, device Device) (Reauthenticated, error) {
	if _, err := s.localUser(ctx, who.UserID); err != nil {
		return Reauthenticated{}, err
	}
	step, err := s.kernel.StepUp.Begin(ctx, localaccount.StepUpRequest{Current: localaccount.Authentication{UserID: kernel.UserID(who.UserID)}})
	if err != nil {
		return Reauthenticated{}, err
	}
	step, err = s.kernel.StepUp.WithPassword(ctx, localaccount.PasswordStepUp{Flow: step.Flow, Password: password, Device: device.Credential})
	if err != nil {
		return Reauthenticated{}, err
	}
	if step.State != localaccount.StepDone || step.Done == nil { // 只要一级，密码对了就该完成
		return Reauthenticated{}, localaccount.NewError(localaccount.CodeActionRequired, "再认证没有走完")
	}
	pair, err := s.signIns.Reissue(ctx, who.UserID, who.SessionID, step.Done.At, time.Time{})
	if errors.Is(err, auth.ErrRevoked) {
		return Reauthenticated{}, ErrSignedOut
	}
	if err != nil {
		return Reauthenticated{}, unavailable("记下认证时刻", err)
	}
	return Reauthenticated{Session: pair, ValidFor: s.recentFor(step.Done.At)}, nil
}

// authenticatedAt 这条会话什么时候认证的；不知道时是零值（= 要先确认一次）。
func (s *Service) authenticatedAt(ctx context.Context, who Caller) (time.Time, error) {
	current, _, err := s.signIns.CurrentSession(ctx, who.UserID, who.SessionID)
	if err != nil {
		return time.Time{}, unavailable("读当前会话", err)
	}
	return current.AuthenticatedAt, nil
}

// recentFor 认证时刻是 at 的会话，还有多久不用再确认；0 = 现在就要。与内核判的是同一个窗口。
func (s *Service) recentFor(at time.Time) time.Duration {
	if at.IsZero() {
		return 0
	}
	window := s.kernel.Policy().ReauthWindow
	return min(max(window-s.now().Sub(at), 0), window)
}
