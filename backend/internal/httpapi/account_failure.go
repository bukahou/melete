package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/accountadmin"
	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/sourcelimit"
)

// 邮箱 + 密码账号的错误 → 状态码、原因码与说明。
//
// 规则由身份内核裁决，错误带着它的码；状态码由这里定，⛔ 不用内核自带的 HTTPStatus：它把「密码不对」「要先再认证」都给成 401，
// 而已登录的接口回 401，网页与 App 会当成令牌失效去续期、甚至登出 —— 确认本人时输错一次密码就被踢下线。

type failureRule struct {
	status  int
	message phrase
	// broken 不该出现的（配置或数据不对），记 ERROR
	broken bool
}

var failureRules = map[localaccount.Code]failureRule{
	localaccount.CodeInvalidCredentials:   {status: http.StatusUnauthorized, message: phrase{"邮箱或密码错误", "メールアドレスまたはパスワードが違います"}},
	localaccount.CodeThrottled:            {status: http.StatusTooManyRequests, message: phrase{"试得太多了，过几分钟再试", "試行回数が多すぎます。しばらくしてからもう一度お試しください"}},
	localaccount.CodeAccountDisabled:      {status: http.StatusForbidden, message: phrase{"这个账号已停用", "このアカウントは停止されているため、ログインできません"}},
	localaccount.CodeAdmissionDenied:      {status: http.StatusForbidden, message: phrase{"现在不开放注册", "現在、新規登録は受け付けていません"}},
	localaccount.CodeInvalidCode:          {status: http.StatusBadRequest, message: phrase{"验证码不对或已过期", "確認コードが違うか、期限が切れています"}},
	localaccount.CodeUsernameTaken:        {status: http.StatusConflict, message: phrase{"用户名已被占用", "このユーザー名はすでに使われています"}},
	localaccount.CodeEmailTaken:           {status: http.StatusConflict, message: phrase{"邮箱已被占用", "このメールアドレスは別のアカウントで使われています"}},
	localaccount.CodePasswordRejected:     {status: http.StatusBadRequest, message: phrase{"新密码不符合要求", "このパスワードは使えません。別のものにしてください"}},
	localaccount.CodeInvalidRequest:       {status: http.StatusBadRequest, message: phrase{"请求不完整或不合法", "リクエストの内容が正しくありません"}},
	localaccount.CodeInvalidUsername:      {status: http.StatusBadRequest, message: phrase{"用户名不符合要求", "このユーザー名は使えません"}},
	localaccount.CodeInvalidEmail:         {status: http.StatusBadRequest, message: phrase{"邮箱地址不正确", "メールアドレスが正しくありません"}},
	localaccount.CodeReauthRequired:       {status: http.StatusForbidden, message: phrase{"登录有一段时间了，请先确认是你本人", "ログインから時間がたっています。先にご本人の確認が必要です"}},
	localaccount.CodeFlowExpired:          {status: http.StatusBadRequest, message: phrase{"已过期，请重新来一次", "期限が切れました。最初からやり直してください"}},
	localaccount.CodeMethodNotAllowed:     {status: http.StatusForbidden, message: phrase{"这个账号不能这样做", "このアカウントではこの操作はできません"}},
	localaccount.CodeActionRequired:       {status: http.StatusConflict, message: phrase{"这个账号要先设一个新密码", "先に新しいパスワードを設定する必要があります"}, broken: true},
	localaccount.CodeSecondFactorRequired: {status: http.StatusConflict, message: unfinishedSignIn, broken: true},
	localaccount.CodeChallengeFailed:      {status: http.StatusBadRequest, message: phrase{"人机验证没有通过", "ロボットではないことを確認できませんでした"}},
	localaccount.CodeUserNotFound:         {status: http.StatusNotFound, message: phrase{"账号不存在", "アカウントが見つかりません"}},
	localaccount.CodeDeliveryUnavailable:  {status: http.StatusServiceUnavailable, message: phrase{"现在发不出邮件，请稍后再试", "今はメールを送信できません。しばらくしてからお試しください"}},
	localaccount.CodeDeliveryFailed:       {status: http.StatusServiceUnavailable, message: phrase{"邮件没发出去，请稍后再试", "メールを送信できませんでした。しばらくしてからお試しください"}},
	localaccount.CodeLookupUnavailable:    {status: http.StatusServiceUnavailable, message: temporarilyUnavailable, broken: true},
	localaccount.CodeMisconfigured:        {status: http.StatusInternalServerError, message: temporarilyUnavailable, broken: true},
	// 下面两种是本应用自己的规则，内核没有
	credentials.CodeEmailUnchangeable: {status: http.StatusConflict, message: phrase{"邮箱验证过了，不能再换", "確認済みのメールアドレスは変更できません"}},
	accountadmin.CodeEmailUnverified:  {status: http.StatusConflict, message: phrase{"这个邮箱还没确认是本人的，设定码只能寄过去", "本人のものと確認できていないメールアドレスです。設定コードはメールで送ってください"}},
}

// accountFlow 出错的是哪一种流程。
type accountFlow int

const (
	flowSignIn          accountFlow = iota // 密码登录
	flowRegistration                       // 注册的两步
	flowRecovery                           // 找回的两步，凭验证码
	flowRecoveryLink                       // 找回的第二步，凭信里的链接
	flowSetup                              // 凭设定码设密码
	flowAccount                            // 已登录，从这里往下都是：看自己的账号
	flowRename                             // 改名字
	flowReauth                             // 确认是本人
	flowPasswordChange                     // 改密码的两步
	flowEmailChange                        // 验证邮箱的两步
	flowUserAdmin                          // 管理员：看用户、锁定、发信，解锁
	flowAccountCreation                    // 管理员建号
	flowSetupCode                          // 管理员发设定码
)

// allAccountFlows 穷举，给测试用。
var allAccountFlows = []accountFlow{
	flowSignIn, flowRegistration, flowRecovery, flowRecoveryLink, flowSetup, flowAccount, flowRename, flowReauth, flowPasswordChange, flowEmailChange,
	flowUserAdmin, flowAccountCreation, flowSetupCode,
}

// signedIn 这种流程要登录才能走。
func (f accountFlow) signedIn() bool { return f >= flowAccount }

// statusFor 已登录的接口不回 401，理由见文件开头。
func (r failureRule) statusFor(flow accountFlow) int {
	if flow.signedIn() && r.status == http.StatusUnauthorized {
		return http.StatusForbidden
	}
	return r.status
}

// shortestRetryAfter 内核没说还要等多久的那一种被限（口令核对排队超时），让客户端等这么久。
const shortestRetryAfter = 5 * time.Second

// accountFailure 一次没做成的回答。
//
// ⛔ 内核的错误文字不对外：里面可能有数据库的报错。认不出的错误按服务出错回。
func accountFailure(ctx context.Context, log *slog.Logger, op string, err error, flow accountFlow) failureResponse {
	var known *localaccount.Error
	if !errors.As(err, &known) {
		known = &localaccount.Error{Code: localaccount.CodeMisconfigured}
	}
	code := known.Code
	rule, mapped := failureRules[code]
	if !mapped { // 内核新加了码：先按服务出错，穷举测试会变红
		code = localaccount.CodeMisconfigured
		rule = failureRules[code]
	}
	if rule.broken && ctx.Err() == nil {
		log.ErrorContext(ctx, "请求处理失败", "op", op, "reason", string(known.Code), "err", err)
	}
	out := failureResponse{status: rule.statusFor(flow), body: api.AuthFailure{Message: messageFor(ctx, code, flow), Reason: string(known.Code)}}
	switch known.Code {
	case localaccount.CodeThrottled:
		out.body.RetryAfter = new(sourcelimit.WholeSeconds(max(known.RetryAfter, shortestRetryAfter)))
	case localaccount.CodeReauthRequired:
		// 没说是哪一种的来自验证邮箱，它只给邮箱 + 密码的账号
		out.body.ReauthMethod = new(string(api.ReauthMethodPassword))
		if need, ok := errors.AsType[*credentials.ReauthRequired](err); ok && need.ThirdParty {
			out.body.ReauthMethod = new(string(api.ReauthMethodThirdParty))
		}
	case localaccount.CodePasswordRejected:
		if len(known.Problems) > 0 {
			out.body.Message, out.body.Problems = passwordProblemsMessage(ctx, known.Problems), listProblems(known.Problems)
		}
	}
	return out
}

// listProblems 新密码不合规则的每一条，给程序的。
func listProblems(problems []localaccount.PasswordProblem) *[]api.PasswordProblem {
	list := make([]api.PasswordProblem, len(problems))
	for i, p := range problems {
		list[i] = api.PasswordProblem{Problem: p.Problem}
		if limit, counted := problemLimit(p); counted {
			list[i].Limit = &limit
		}
	}
	return &list
}

// failureResponse 状态码由原因码定的回答，满足生成层各接口的回答类型。
type failureResponse struct {
	status int
	body   api.AuthFailure
}

func (f failureResponse) write(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	if f.body.RetryAfter != nil {
		w.Header().Set("Retry-After", strconv.Itoa(*f.body.RetryAfter))
	}
	w.WriteHeader(f.status)
	return json.NewEncoder(w).Encode(f.body)
}

func (f failureResponse) VisitPasswordLoginResponse(w http.ResponseWriter) error { return f.write(w) }
func (f failureResponse) VisitSendRegistrationCodeResponse(w http.ResponseWriter) error {
	return f.write(w)
}
func (f failureResponse) VisitRegisterResponse(w http.ResponseWriter) error { return f.write(w) }
func (f failureResponse) VisitSendRecoveryCodeResponse(w http.ResponseWriter) error {
	return f.write(w)
}
func (f failureResponse) VisitCompleteRecoveryResponse(w http.ResponseWriter) error {
	return f.write(w)
}
func (f failureResponse) VisitSetupPasswordResponse(w http.ResponseWriter) error  { return f.write(w) }
func (f failureResponse) VisitGetAccountResponse(w http.ResponseWriter) error     { return f.write(w) }
func (f failureResponse) VisitRenameAccountResponse(w http.ResponseWriter) error  { return f.write(w) }
func (f failureResponse) VisitReauthenticateResponse(w http.ResponseWriter) error { return f.write(w) }
func (f failureResponse) VisitSendPasswordChangeCodeResponse(w http.ResponseWriter) error {
	return f.write(w)
}
func (f failureResponse) VisitChangePasswordResponse(w http.ResponseWriter) error { return f.write(w) }
func (f failureResponse) VisitSendEmailChangeCodeResponse(w http.ResponseWriter) error {
	return f.write(w)
}
func (f failureResponse) VisitConfirmEmailChangeResponse(w http.ResponseWriter) error {
	return f.write(w)
}

func (f failureResponse) VisitCreateAdminUserResponse(w http.ResponseWriter) error { return f.write(w) }
func (f failureResponse) VisitGetAdminUserResponse(w http.ResponseWriter) error    { return f.write(w) }
func (f failureResponse) VisitIssueSetupCodeResponse(w http.ResponseWriter) error  { return f.write(w) }
func (f failureResponse) VisitUnlockUserResponse(w http.ResponseWriter) error      { return f.write(w) }
func (f failureResponse) VisitListLockoutsResponse(w http.ResponseWriter) error    { return f.write(w) }
func (f failureResponse) VisitUnlockAddressResponse(w http.ResponseWriter) error   { return f.write(w) }
func (f failureResponse) VisitGetMailReportResponse(w http.ResponseWriter) error   { return f.write(w) }

// signedOut 做到一半，手里这条会话已经在别处结束了：与访问令牌失效是同一个回答，客户端照常去续期、续不上就重新登录。
type signedOut struct{ message string }

func (s signedOut) VisitReauthenticateResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	return json.NewEncoder(w).Encode(api.Error{Message: s.message})
}
