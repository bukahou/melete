package httpapi

import (
	"context"
	"errors"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/access"
	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/accountadmin"
	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/maillog"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 管理员管邮箱 + 密码的账号：建号、看一个人、发设定码、锁定、发信。
//
// 不是 admin 与没有这个用户都是 404，⛔ 不暴露「有这个接口」；其余没做成的见 account_failure.go。

func (s *Server) CreateAdminUser(ctx context.Context, req api.CreateAdminUserRequestObject) (api.CreateAdminUserResponseObject, error) {
	who, err := s.caller(ctx, "CreateAdminUser")
	if err != nil {
		return nil, err
	}
	created, err := s.accountAdmin.CreateAccount(ctx, who, accountadmin.NewAccount{
		Name: firstGiven(req.Body.Name, req.Body.Username), Email: req.Body.Email,
		EmailVerified: deref(req.Body.EmailVerified), SendByEmail: deref(req.Body.SendByEmail),
	})
	if missing, ok := adminNotFound(ctx, err); ok {
		return api.CreateAdminUser404JSONResponse{NotFoundJSONResponse: missing}, nil
	}
	if err != nil {
		return s.notDone(ctx, "CreateAdminUser", asUnavailable(err), flowAccountCreation), nil
	}
	out := api.CreateAdminUser201JSONResponse{User: toAdminUser(created.User)}
	switch code := created.SetupCode; {
	case code == nil: // 没发出来
	case code.Sent():
		out.SetupCodeSent = new(toSetupCodeSent(*code))
	default:
		out.SetupCode = new(toSetupCode(*code))
	}
	return out, nil
}

func (s *Server) GetAdminUser(ctx context.Context, req api.GetAdminUserRequestObject) (api.GetAdminUserResponseObject, error) {
	who, err := s.caller(ctx, "GetAdminUser")
	if err != nil {
		return nil, err
	}
	detail, err := s.accountAdmin.InspectUser(ctx, who, targetUser(req.UserId))
	if missing, ok := adminNotFound(ctx, err); ok {
		return api.GetAdminUser404JSONResponse{NotFoundJSONResponse: missing}, nil
	}
	if err != nil {
		return s.notDone(ctx, "GetAdminUser", asUnavailable(err), flowUserAdmin), nil
	}
	out := api.GetAdminUser200JSONResponse{User: toAdminUser(detail.User), ActiveSessions: detail.ActiveSessions,
		CanReturnSetupCode: detail.SetupCode.CanReturn, CanSendSetupCode: detail.SetupCode.CanSend, SetupCodeBlocked: optional(string(detail.SetupCode.Blocked))}
	if detail.Lockout != nil {
		out.Lockout = new(toLockout(*detail.Lockout))
	}
	return out, nil
}

func (s *Server) IssueSetupCode(ctx context.Context, req api.IssueSetupCodeRequestObject) (api.IssueSetupCodeResponseObject, error) {
	who, err := s.caller(ctx, "IssueSetupCode")
	if err != nil {
		return nil, err
	}
	issued, err := s.accountAdmin.IssueSetupCode(ctx, who, targetUser(req.UserId), accountadmin.SetupCodeRequest{
		SuspectedCompromise: deref(req.Body.SuspectedCompromise), SendByEmail: deref(req.Body.SendByEmail),
	})
	if missing, ok := adminNotFound(ctx, err); ok {
		return api.IssueSetupCode404JSONResponse{NotFoundJSONResponse: missing}, nil
	}
	if err != nil {
		return s.notDone(ctx, "IssueSetupCode", asUnavailable(err), flowSetupCode), nil
	}
	var signedOut *api.SetupSignedOut
	if issued.SignedOut != nil {
		signedOut = &api.SetupSignedOut{Complete: issued.SignedOut.Complete, Devices: issued.SignedOut.Devices}
	}
	if issued.Sent() {
		return api.IssueSetupCode202JSONResponse{SetupCodeSent: toSetupCodeSent(issued.SetupCode), SignedOut: signedOut}, nil
	}
	return api.IssueSetupCode200JSONResponse{SetupCode: toSetupCode(issued.SetupCode), SignedOut: signedOut}, nil
}

func (s *Server) UnlockUser(ctx context.Context, req api.UnlockUserRequestObject) (api.UnlockUserResponseObject, error) {
	who, err := s.caller(ctx, "UnlockUser")
	if err != nil {
		return nil, err
	}
	unlocked, err := s.accountAdmin.UnlockAccount(ctx, who, targetUser(req.UserId))
	if missing, ok := adminNotFound(ctx, err); ok {
		return api.UnlockUser404JSONResponse{NotFoundJSONResponse: missing}, nil
	}
	if err != nil {
		return s.notDone(ctx, "UnlockUser", asUnavailable(err), flowUserAdmin), nil
	}
	return api.UnlockUser200JSONResponse{Unlocked: unlocked}, nil
}

func (s *Server) ListLockouts(ctx context.Context, _ api.ListLockoutsRequestObject) (api.ListLockoutsResponseObject, error) {
	who, err := s.caller(ctx, "ListLockouts")
	if err != nil {
		return nil, err
	}
	held, err := s.accountAdmin.ListLockouts(ctx, who)
	if missing, ok := adminNotFound(ctx, err); ok {
		return api.ListLockouts404JSONResponse{NotFoundJSONResponse: missing}, nil
	}
	if err != nil {
		return s.notDone(ctx, "ListLockouts", asUnavailable(err), flowUserAdmin), nil
	}
	out := api.Lockouts{UnknownNames: held.UnknownNames}
	out.Accounts = make([]struct {
		Lockout api.Lockout    `json:"lockout"`
		User    api.LockedUser `json:"user"`
	}, len(held.Accounts))
	for i, a := range held.Accounts {
		out.Accounts[i].User = api.LockedUser{Id: string(a.Account.ID), Email: optional(a.Account.Email), DisplayName: a.Account.DisplayName, Username: a.Account.Username}
		out.Accounts[i].Lockout = toLockout(a.Lockout)
	}
	out.Addresses = make([]struct {
		Address string      `json:"address"`
		Lockout api.Lockout `json:"lockout"`
	}, len(held.Addresses))
	for i, a := range held.Addresses {
		out.Addresses[i].Address, out.Addresses[i].Lockout = a.Address, toLockout(a.Lockout)
	}
	return api.ListLockouts200JSONResponse(out), nil
}

func (s *Server) UnlockAddress(ctx context.Context, req api.UnlockAddressRequestObject) (api.UnlockAddressResponseObject, error) {
	who, err := s.caller(ctx, "UnlockAddress")
	if err != nil {
		return nil, err
	}
	unlocked, err := s.accountAdmin.UnlockAddress(ctx, who, req.Body.Address)
	if missing, ok := adminNotFound(ctx, err); ok {
		return api.UnlockAddress404JSONResponse{NotFoundJSONResponse: missing}, nil
	}
	if err != nil {
		return s.notDone(ctx, "UnlockAddress", asUnavailable(err), flowUserAdmin), nil
	}
	return api.UnlockAddress200JSONResponse{Unlocked: unlocked}, nil
}

func (s *Server) GetMailReport(ctx context.Context, _ api.GetMailReportRequestObject) (api.GetMailReportResponseObject, error) {
	who, err := s.caller(ctx, "GetMailReport")
	if err != nil {
		return nil, err
	}
	report, err := s.accountAdmin.MailReport(ctx, who)
	if missing, ok := adminNotFound(ctx, err); ok {
		return api.GetMailReport404JSONResponse{NotFoundJSONResponse: missing}, nil
	}
	if err != nil {
		return s.notDone(ctx, "GetMailReport", asUnavailable(err), flowUserAdmin), nil
	}
	out := api.MailReport{Configured: report.Configured, Days: int(maillog.ReportWindow.Hours() / 24), Sent: report.Sent, Failed: report.Failed}
	if !report.LastSentAt.IsZero() {
		out.LastSentAt = &report.LastSentAt
	}
	out.RecentFailures = make([]struct {
		At     time.Time `json:"at"`
		Cause  string    `json:"cause"`
		Letter string    `json:"letter"`
	}, len(report.RecentFailures))
	for i, f := range report.RecentFailures {
		out.RecentFailures[i].At, out.RecentFailures[i].Letter, out.RecentFailures[i].Cause = f.At, f.Letter, f.Cause
	}
	return api.GetMailReport200JSONResponse(out), nil
}

// ============ 换算 ============

// adminNotFound 不是 admin、没有这个用户：对外都是 404。
func adminNotFound(ctx context.Context, err error) (api.NotFoundJSONResponse, bool) {
	switch {
	case errors.Is(err, access.ErrNotAdmin):
		return notFound(noSuchThing.in(ctx)), true
	case errors.Is(err, access.ErrNotFound):
		return notFound(noSuchUser.in(ctx)), true
	default:
		return api.NotFoundJSONResponse{}, false
	}
}

// asUnavailable 没带原因码的是库查不了：说暂时不可用。原来的错误照样进日志。
func asUnavailable(err error) error {
	if _, known := errors.AsType[*localaccount.Error](err); known {
		return err
	}
	return errors.Join(localaccount.NewError(localaccount.CodeLookupUnavailable, "暂时查不了"), err)
}

// targetUser 路径里的编号；不成样子的换成一个不会有人的编号，与「没有这个用户」同一个回答。
func targetUser(raw string) userid.UserID {
	if _, err := userid.Encode(raw); err != nil {
		return nobody
	}
	return userid.UserID(raw)
}

const nobody userid.UserID = "00000000-0000-0000-0000-000000000000"

// providerNames 上游给人看的名字，管理页与「我的」共用。没列的（登录中转之类的内部名字）不给，界面说「第三方」。
var providerNames = map[string]string{"google": "Google"}

func toAdminUser(u access.User) api.AdminUser {
	out := api.AdminUser{
		Id: string(u.ID), DisplayName: u.DisplayName, Tier: api.Tier(u.Tier), CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt,
		Email: optional(u.Email), AvatarUrl: optional(u.AvatarURL), Username: optional(u.SignIn.Username),
		EmailVerified: u.SignIn.EmailVerified, PasswordSet: u.SignIn.PasswordSet, ProviderName: optional(providerNames[u.SignIn.Provider]),
	}
	switch u.SignIn.Kind {
	case account.KindLocal:
		out.SignInMethod = new(string(api.SignInMethodPassword))
	case account.KindThirdParty:
		out.SignInMethod = new(string(api.SignInMethodThirdParty))
	}
	return out
}

func toSetupCode(c accountadmin.SetupCode) api.SetupCode {
	return api.SetupCode{Email: c.Email, Username: c.Email, Code: c.Code, SetupUrl: c.SetupURL, ExpiresIn: wholeSeconds(c.ValidFor)}
}

func toSetupCodeSent(c accountadmin.SetupCode) api.SetupCodeSent {
	return api.SetupCodeSent{Email: c.Email, ExpiresIn: wholeSeconds(c.ValidFor)}
}

func toLockout(l accountadmin.Lockout) api.Lockout {
	return api.Lockout{Failures: l.Failures, LockedUntil: l.Until}
}
