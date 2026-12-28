package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/credentials"
	"github.com/bukahou/melete/backend/internal/sourcelimit"
)

// 用户名 + 密码账号的错误 → 状态码、原因码与说明。
//
// 规则由身份内核裁决，错误带着它的码；状态码由这里定，⛔ 不用内核自带的 HTTPStatus：它把「密码不对」「要先再认证」都给成 401，
// 而已登录的接口回 401，网页与 App 会当成令牌失效去续期、甚至登出 —— 确认本人时输错一次密码就被踢下线。

type failureRule struct {
	status  int
	message string
	// broken 不该出现的（配置或数据不对），记 ERROR
	broken bool
}

const temporarilyUnavailable = "服务暂时不可用，请稍后再试"

var failureRules = map[localaccount.Code]failureRule{
	localaccount.CodeInvalidCredentials:   {status: http.StatusUnauthorized, message: "用户名或密码错误"},
	localaccount.CodeThrottled:            {status: http.StatusTooManyRequests, message: "试得太多了，过几分钟再试"},
	localaccount.CodeAccountDisabled:      {status: http.StatusForbidden, message: "这个账号已停用"},
	localaccount.CodeAdmissionDenied:      {status: http.StatusForbidden, message: "现在不开放注册"},
	localaccount.CodeInvalidCode:          {status: http.StatusBadRequest, message: "验证码不对或已过期"},
	localaccount.CodeUsernameTaken:        {status: http.StatusConflict, message: "用户名已被占用"},
	localaccount.CodeEmailTaken:           {status: http.StatusConflict, message: "邮箱已被占用"},
	localaccount.CodePasswordRejected:     {status: http.StatusBadRequest, message: "新密码不符合要求"},
	localaccount.CodeInvalidRequest:       {status: http.StatusBadRequest, message: "请求不完整或不合法"},
	localaccount.CodeInvalidUsername:      {status: http.StatusBadRequest, message: "用户名不符合要求"},
	localaccount.CodeInvalidEmail:         {status: http.StatusBadRequest, message: "邮箱地址不正确"},
	localaccount.CodeReauthRequired:       {status: http.StatusForbidden, message: "登录有一段时间了，请先确认是你本人"},
	localaccount.CodeFlowExpired:          {status: http.StatusBadRequest, message: "已过期，请重新来一次"},
	localaccount.CodeMethodNotAllowed:     {status: http.StatusForbidden, message: "这个账号不能这样做"},
	localaccount.CodeActionRequired:       {status: http.StatusConflict, message: "登录还差一步没有完成", broken: true},
	localaccount.CodeSecondFactorRequired: {status: http.StatusConflict, message: "登录还差一步没有完成", broken: true},
	localaccount.CodeChallengeFailed:      {status: http.StatusBadRequest, message: "人机验证没有通过"},
	localaccount.CodeUserNotFound:         {status: http.StatusNotFound, message: "账号不存在"},
	localaccount.CodeDeliveryUnavailable:  {status: http.StatusServiceUnavailable, message: "现在发不出邮件，请稍后再试"},
	localaccount.CodeDeliveryFailed:       {status: http.StatusServiceUnavailable, message: "邮件没发出去，请稍后再试"},
	localaccount.CodeLookupUnavailable:    {status: http.StatusServiceUnavailable, message: temporarilyUnavailable, broken: true},
	localaccount.CodeMisconfigured:        {status: http.StatusInternalServerError, message: temporarilyUnavailable, broken: true},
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
	flowEmailChange                        // 换邮箱的两步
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

// flowMessages 同一个原因码，在某种流程里要说得更具体的。
var flowMessages = map[accountFlow]map[localaccount.Code]string{
	flowRegistration: {localaccount.CodeInvalidRequest: invalidNameMessage},
	flowRecoveryLink: {localaccount.CodeInvalidCode: "链接已经失效，请重新申请"},
	flowSetup:        {localaccount.CodeInvalidCode: "登录名或设定码不对，或设定码已过期"},
	flowRename:       {localaccount.CodeInvalidRequest: invalidNameMessage},
	flowReauth:       {localaccount.CodeInvalidCredentials: "密码不对"},
	flowEmailChange:  {localaccount.CodeInvalidRequest: "和现在的邮箱一样"},
	flowAccountCreation: {
		localaccount.CodeInvalidRequest: invalidNameMessage, localaccount.CodeMethodNotAllowed: "这个环境不许新建账号",
	},
	flowSetupCode: {localaccount.CodeMethodNotAllowed: "不能给这个账号发设定码"},
}

const invalidNameMessage = "名字太长，或里面有不能用的字符"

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
	rule, mapped := failureRules[known.Code]
	if !mapped { // 内核新加了码：先按服务出错，穷举测试会变红
		rule = failureRules[localaccount.CodeMisconfigured]
	}
	if rule.broken && ctx.Err() == nil {
		log.ErrorContext(ctx, "请求处理失败", "op", op, "reason", string(known.Code), "err", err)
	}
	out := failureResponse{status: rule.statusFor(flow), body: api.AuthFailure{Message: rule.message, Reason: string(known.Code)}}
	if message, specific := flowMessages[flow][known.Code]; specific {
		out.body.Message = message
	}
	switch known.Code {
	case localaccount.CodeThrottled:
		out.body.RetryAfter = new(sourcelimit.WholeSeconds(max(known.RetryAfter, shortestRetryAfter)))
	case localaccount.CodeReauthRequired:
		// 没说是哪一种的来自换邮箱，它只给用户名 + 密码的账号
		out.body.ReauthMethod = new(api.ReauthMethodPassword)
		if need, ok := errors.AsType[*credentials.ReauthRequired](err); ok && need.ThirdParty {
			out.body.ReauthMethod = new(api.ReauthMethodThirdParty)
		}
	case localaccount.CodePasswordRejected:
		if len(known.Problems) > 0 {
			out.body.Message, out.body.Problems = passwordProblems(known.Problems)
		}
	}
	return out
}

// passwordProblems 新密码不合规则的每一条：给人看的一句，与给程序的列表。
func passwordProblems(problems []localaccount.PasswordProblem) (message string, listed *[]api.PasswordProblem) {
	texts, list := make([]string, len(problems)), make([]api.PasswordProblem, len(problems))
	for i, p := range problems {
		texts[i], list[i] = passwordProblemText(p), api.PasswordProblem{Problem: p.Problem}
		switch p.Problem {
		case localaccount.ProblemTooShort:
			list[i].Limit = new(p.Params["min"])
		case localaccount.ProblemTooLong:
			list[i].Limit = new(p.Params["max"])
		}
	}
	return "新密码" + strings.Join(texts, "，"), &list
}

func passwordProblemText(p localaccount.PasswordProblem) string {
	switch p.Problem {
	case localaccount.ProblemTooShort:
		return fmt.Sprintf("太短，至少 %d 位", p.Params["min"])
	case localaccount.ProblemTooLong:
		return fmt.Sprintf("太长，最多 %d 位", p.Params["max"])
	case localaccount.ProblemCommon:
		return "太常见了，换一个"
	case localaccount.ProblemSameAsIdentifier:
		return "不能和用户名或邮箱相同"
	case localaccount.ProblemInvalidCharacters:
		return "里有不能用的字符"
	case localaccount.ProblemSameAsCurrent:
		return "不能和现在的一样"
	case localaccount.ProblemBreached:
		return "在别处泄露过，换一个"
	default: // 内核新加的：测试会变红
		return "不符合要求"
	}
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
type signedOut struct{}

func (signedOut) VisitReauthenticateResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	return json.NewEncoder(w).Encode(api.Error{Message: "登录已经失效，请重新登录"})
}
