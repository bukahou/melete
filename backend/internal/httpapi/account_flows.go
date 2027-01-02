package httpapi

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/auth"
	"github.com/bukahou/melete/backend/internal/clientsource"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/httpauth"
)

// 邮箱 + 密码账号自己能做的事：注册、找回、凭设定码设密码、改密码、验证邮箱、确认是本人、改名字。
// 没做成的各种回答见 account_failure.go。

// GetAccountOptions 页面要的规则与开关，不用登录。
func (s *Server) GetAccountOptions(context.Context, api.GetAccountOptionsRequestObject) (api.GetAccountOptionsResponseObject, error) {
	rules := s.credentials.Rules()
	out := api.GetAccountOptions200JSONResponse{
		RegistrationOpen: rules.RegistrationOpen, MailAvailable: rules.MailAvailable,
		SignInIdentifiers: rules.SignInIdentifiers, NameMinLength: rules.NameMinLength, NameMaxLength: rules.NameMaxLength, ReauthWindow: wholeSeconds(rules.ReauthWindow),
		RecoveryLinkExpiresIn: wholeSeconds(rules.LinkTTL), SetupCodeExpiresIn: wholeSeconds(rules.SetupCodeTTL),
	}
	out.Username.MinLength, out.Username.MaxLength, out.Username.Pattern = rules.LegacyUsernameMinLength, rules.LegacyUsernameMaxLength, rules.LegacyUsernamePattern
	out.Password.MinLength, out.Password.MaxLength = rules.PasswordMinLength, rules.PasswordMaxLength
	out.Password.Rejects = rules.PasswordRejects
	out.Code.Length, out.Code.ExpiresIn, out.Code.ResendAfter = rules.CodeLength, wholeSeconds(rules.CodeTTL), wholeSeconds(rules.ResendAfter)
	return out, nil
}

// ============ 不用登录 ============

func (s *Server) SendRegistrationCode(ctx context.Context, req api.SendRegistrationCodeRequestObject) (api.SendRegistrationCodeResponseObject, error) {
	if err := s.credentials.SendRegistrationCode(ctx, firstGiven(req.Body.DisplayName, req.Body.Username), req.Body.Email); err != nil {
		return s.notDone(ctx, "SendRegistrationCode", err, flowRegistration), nil
	}
	return api.SendRegistrationCode204Response{}, nil
}

func (s *Server) Register(ctx context.Context, req api.RegisterRequestObject) (api.RegisterResponseObject, error) {
	done, err := s.credentials.Register(ctx, credentials.Registration{
		Name:  firstGiven(req.Body.DisplayName, req.Body.Name, req.Body.Username),
		Email: req.Body.Email, Code: req.Body.Code, Password: req.Body.Password,
		Device: deviceOf(ctx, req.Body.DeviceCredential, req.Body.DeviceInfo),
	})
	if err != nil {
		return s.notDone(ctx, "Register", err, flowRegistration), nil
	}
	return api.Register200JSONResponse{PasswordIsSetJSONResponse: toPasswordSet(done)}, nil
}

func (s *Server) SendRecoveryCode(ctx context.Context, req api.SendRecoveryCodeRequestObject) (api.SendRecoveryCodeResponseObject, error) {
	if err := s.credentials.SendRecoveryCode(ctx, req.Body.Email, deviceOf(ctx, req.Body.DeviceCredential, nil)); err != nil {
		return s.notDone(ctx, "SendRecoveryCode", err, flowRecovery), nil
	}
	return api.SendRecoveryCode204Response{}, nil
}

func (s *Server) CompleteRecovery(ctx context.Context, req api.CompleteRecoveryRequestObject) (api.CompleteRecoveryResponseObject, error) {
	link := localaccount.RecoveryLinkToken(deref(req.Body.Link))
	done, err := s.credentials.Recover(ctx, credentials.Recovery{
		Email: deref(req.Body.Email), Code: deref(req.Body.Code), Link: link, NewPassword: req.Body.NewPassword,
		Device: deviceOf(ctx, req.Body.DeviceCredential, req.Body.DeviceInfo),
	})
	if err != nil {
		flow := flowRecovery
		if link != "" {
			flow = flowRecoveryLink
		}
		return s.notDone(ctx, "CompleteRecovery", err, flow), nil
	}
	return api.CompleteRecovery200JSONResponse{PasswordIsSetJSONResponse: toPasswordSet(done)}, nil
}

func (s *Server) SetupPassword(ctx context.Context, req api.SetupPasswordRequestObject) (api.SetupPasswordResponseObject, error) {
	done, err := s.credentials.AcceptSetupCode(ctx, credentials.SetupAcceptance{
		Identifier: req.Body.Identifier, Code: req.Body.Code, NewPassword: req.Body.NewPassword,
		Device: deviceOf(ctx, req.Body.DeviceCredential, req.Body.DeviceInfo),
	})
	if err != nil {
		return s.notDone(ctx, "SetupPassword", err, flowSetup), nil
	}
	return api.SetupPassword200JSONResponse{PasswordIsSetJSONResponse: toPasswordSet(done)}, nil
}

// ============ 要登录 ============

func (s *Server) GetAccount(ctx context.Context, _ api.GetAccountRequestObject) (api.GetAccountResponseObject, error) {
	who, err := s.caller(ctx, "GetAccount")
	if err != nil {
		return nil, err
	}
	mine, err := s.credentials.Overview(ctx, who)
	if err != nil {
		return s.notDone(ctx, "GetAccount", err, flowAccount), nil
	}
	out := api.GetAccount200JSONResponse{
		SignInMethod: string(api.SignInMethodPassword), ReauthMethod: string(api.ReauthMethodPassword), Name: mine.Name,
		EmailVerified: mine.EmailVerified, CanChangePassword: mine.CanChangePassword, CanChangeEmail: mine.CanChangeEmail, CanRename: mine.CanRename,
		RecentAuthFor: wholeSeconds(mine.RecentFor), Username: optional(mine.Username), Email: optional(mine.Email), Provider: optional(mine.Provider),
		ProviderName: optional(providerNames[mine.Provider]),
	}
	if mine.ThirdParty {
		out.SignInMethod, out.ReauthMethod = string(api.SignInMethodThirdParty), string(api.ReauthMethodThirdParty)
	}
	return out, nil
}

func (s *Server) RenameAccount(ctx context.Context, req api.RenameAccountRequestObject) (api.RenameAccountResponseObject, error) {
	who, err := s.caller(ctx, "RenameAccount")
	if err != nil {
		return nil, err
	}
	name, err := s.credentials.Rename(ctx, who, req.Body.Name)
	if err != nil {
		return s.notDone(ctx, "RenameAccount", err, flowRename), nil
	}
	return api.RenameAccount200JSONResponse{Name: name}, nil
}

func (s *Server) Reauthenticate(ctx context.Context, req api.ReauthenticateRequestObject) (api.ReauthenticateResponseObject, error) {
	who, err := s.caller(ctx, "Reauthenticate")
	if err != nil {
		return nil, err
	}
	done, err := s.credentials.Reauthenticate(ctx, who, req.Body.Password, deviceOf(ctx, req.Body.DeviceCredential, nil))
	if errors.Is(err, credentials.ErrSignedOut) {
		return signedOut{signInEnded.in(ctx)}, nil
	}
	if err != nil {
		return s.notDone(ctx, "Reauthenticate", err, flowReauth), nil
	}
	return api.Reauthenticate200JSONResponse{Session: toTokenPair(done.Session), RecentAuthFor: wholeSeconds(done.ValidFor)}, nil
}

func (s *Server) SendPasswordChangeCode(ctx context.Context, req api.SendPasswordChangeCodeRequestObject) (api.SendPasswordChangeCodeResponseObject, error) {
	who, err := s.caller(ctx, "SendPasswordChangeCode")
	if err != nil {
		return nil, err
	}
	if err := s.credentials.SendPasswordChangeCode(ctx, who, deviceOf(ctx, req.Body.DeviceCredential, nil)); err != nil {
		return s.notDone(ctx, "SendPasswordChangeCode", err, flowPasswordChange), nil
	}
	return api.SendPasswordChangeCode204Response{}, nil
}

func (s *Server) ChangePassword(ctx context.Context, req api.ChangePasswordRequestObject) (api.ChangePasswordResponseObject, error) {
	who, err := s.caller(ctx, "ChangePassword")
	if err != nil {
		return nil, err
	}
	done, err := s.credentials.ChangePassword(ctx, who, req.Body.Code, req.Body.NewPassword, deviceOf(ctx, req.Body.DeviceCredential, nil))
	if err != nil {
		return s.notDone(ctx, "ChangePassword", err, flowPasswordChange), nil
	}
	return api.ChangePassword200JSONResponse{PasswordBreached: done.Breached, Device: toDeviceCredential(done.Device)}, nil
}

func (s *Server) SendEmailChangeCode(ctx context.Context, req api.SendEmailChangeCodeRequestObject) (api.SendEmailChangeCodeResponseObject, error) {
	who, err := s.caller(ctx, "SendEmailChangeCode")
	if err != nil {
		return nil, err
	}
	if err := s.credentials.SendEmailChangeCode(ctx, who, req.Body.NewEmail); err != nil {
		return s.notDone(ctx, "SendEmailChangeCode", err, flowEmailChange), nil
	}
	return api.SendEmailChangeCode204Response{}, nil
}

func (s *Server) ConfirmEmailChange(ctx context.Context, req api.ConfirmEmailChangeRequestObject) (api.ConfirmEmailChangeResponseObject, error) {
	who, err := s.caller(ctx, "ConfirmEmailChange")
	if err != nil {
		return nil, err
	}
	done, err := s.credentials.ConfirmEmailChange(ctx, who, req.Body.Code)
	if err != nil {
		return s.notDone(ctx, "ConfirmEmailChange", err, flowEmailChange), nil
	}
	return api.ConfirmEmailChange200JSONResponse{Email: done.Email, Session: toSession(done.Session)}, nil
}

// ============ 换算 ============

func (s *Server) notDone(ctx context.Context, op string, err error, flow accountFlow) failureResponse {
	return accountFailure(ctx, s.log, op, err, flow)
}

// caller 登录着的人与他正在用的会话，都取自访问令牌。
func (s *Server) caller(ctx context.Context, op string) (credentials.Caller, error) {
	id, err := s.requireAccount(ctx, op)
	if err != nil {
		return credentials.Caller{}, err
	}
	sessionID, _ := httpauth.SessionID(ctx)
	return credentials.Caller{UserID: string(id), SessionID: sessionID}, nil
}

func deviceOf(ctx context.Context, credential, info *string) credentials.Device {
	return credentials.Device{
		Credential: localaccount.DeviceCredentials(deref(credential)), Info: deref(info), ClientIP: clientsource.AddressFrom(ctx),
	}
}

func toPasswordSet(done credentials.PasswordSet) api.PasswordIsSetJSONResponse {
	return api.PasswordIsSetJSONResponse{Session: toSession(done.Session), PasswordBreached: done.Breached}
}

// toSession 这台设备的登录；没登录上时没有。
func toSession(pair *auth.Pair) *api.TokenPair {
	if pair == nil {
		return nil
	}
	return new(toTokenPair(pair))
}

func toDeviceCredential(device localaccount.DeviceCredentials) *api.DeviceCredential {
	if device == "" {
		return nil
	}
	return &api.DeviceCredential{Credential: string(device), ExpiresIn: wholeSeconds(localaccount.DeviceCredentialsMaxAge)}
}

// wholeSeconds 给客户端的都是「还有多少秒」，不给时刻：客户端的钟不准也不受影响。
func wholeSeconds(d time.Duration) int { return int(d / time.Second) }

// firstGiven 同一格的新旧几个字段里，第一个填了的：新的在前，旧的客户端只给得出后面的。
func firstGiven(fields ...*string) string {
	for _, field := range fields {
		if text := deref(field); strings.TrimSpace(text) != "" {
			return text
		}
	}
	return ""
}

func optional(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}
