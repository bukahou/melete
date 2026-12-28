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

	"github.com/bukahou/melete/backend/internal/api"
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

// statusFor 已登录的接口不回 401，理由见文件开头。
func (r failureRule) statusFor(signedIn bool) int {
	if signedIn && r.status == http.StatusUnauthorized {
		return http.StatusForbidden
	}
	return r.status
}

// shortestRetryAfter 内核没说还要等多久的那一种被限（口令核对排队超时），让客户端等这么久。
const shortestRetryAfter = 5 * time.Second

// accountFailure 一次没做成的回答。signedIn = 这个接口要登录才能用。
//
// ⛔ 内核的错误文字不对外：里面可能有数据库的报错。认不出的错误按服务出错回。
func accountFailure(ctx context.Context, log *slog.Logger, op string, err error, signedIn bool) failureResponse {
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
	out := failureResponse{status: rule.statusFor(signedIn), body: api.AuthFailure{Message: rule.message, Reason: string(known.Code)}}
	if known.Code == localaccount.CodeThrottled {
		out.body.RetryAfter = new(sourcelimit.WholeSeconds(max(known.RetryAfter, shortestRetryAfter)))
	}
	return out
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
