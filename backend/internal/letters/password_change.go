package letters

import (
	"context"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

// PurposePasswordChange 本站自己加的一种信：登录着的人改密码，往他自己的邮箱发的验证码。
//
// 内核没有「凭验证码改口令」，借的是找回那一套，发出来的信也说自己是找回；而收信的人没有申请过找回，也不该去点「设新密码」。
const PurposePasswordChange messages.Purpose = "change_password"

type passwordChangeKey struct{}

// ForPasswordChange 在返回的 ctx 上走的找回，其实是登录着的人在改密码。内核寄信时用的 ctx 带着请求里的值（只是不随它取消）。
func ForPasswordChange(ctx context.Context) context.Context {
	return context.WithValue(ctx, passwordChangeKey{}, true)
}

// Actual 这封信其实是哪一种：改密码时，找回的验证码换成改密码的（不带链接），「找回完成」换成「密码已更改」。别的原样返回。
func Actual(ctx context.Context, m messages.Message) messages.Message {
	if changing, _ := ctx.Value(passwordChangeKey{}).(bool); !changing {
		return m
	}
	switch {
	case m.Notice == messages.NoticeRecoveryCompleted:
		m.Notice = messages.NoticePasswordChanged
	case m.Notice == "" && m.Purpose == messages.PurposeRecoverPassword:
		m.Purpose, m.Link, m.LinkValidFor = PurposePasswordChange, "", 0
	}
	return m
}
