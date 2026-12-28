package mailer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"slices"
)

// Cause 一封信没寄出去的原因大类。
type Cause string

const (
	CauseUnreachable Cause = "unreachable" // 连不上，或说到一半断了
	CauseInsecure    Cause = "insecure"    // 服务器不给加密，或证书不对；⛔ 不退回明文
	CauseAuth        Cause = "auth"        // 发信账号没通过认证
	CauseRefused     Cause = "refused"     // 服务器明说不收
	CauseTimeout     Cause = "timeout"
	CauseOther       Cause = "other" // 还没走到投递就出的错，如信拼不出来
)

// needsOperator 要人去改配置的：再寄多少封都一样。别的可能是一时的。
func (c Cause) needsOperator() bool { return c == CauseAuth || c == CauseInsecure }

var causeNotes = map[Cause]string{
	CauseUnreachable: "连不上发信服务器",
	CauseInsecure:    "发信服务器不支持加密，或证书不对",
	CauseAuth:        "发信账号没通过认证",
	CauseRefused:     "发信服务器拒收",
	CauseTimeout:     "等发信服务器超时",
}

// DeliveryError 没寄出去。它会进日志，所以只说大类与服务器回答的代码：⛔ 不带原来的错误，服务器的回答里常有收件地址。
type DeliveryError struct {
	Cause Cause
	// Code 服务器回答的代码（如 535、554）；0 = 没回答
	Code int
}

func (e *DeliveryError) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("%s（%d）", causeNotes[e.Cause], e.Code)
	}
	return causeNotes[e.Cause]
}

// authReplies 要先登录、或登录没通过时的回答（RFC 4954）。
var authReplies = []int{454, 530, 534, 535, 538}

// stage 说到哪一步出的错。
type stage int

const (
	connecting stage = iota
	securing
	authenticating
	delivering
)

// classify 按走到哪一步、错误的类型与回答的代码分类，⛔ 不在错误的文字里找词。
func classify(ctx context.Context, at stage, err error) *DeliveryError {
	var reply *textproto.Error
	var network net.Error
	answered := errors.As(err, &reply)
	timedOut := ctx.Err() != nil || errors.As(err, &network) && network.Timeout()
	switch {
	case answered && (at == authenticating || slices.Contains(authReplies, reply.Code)):
		return &DeliveryError{Cause: CauseAuth, Code: reply.Code}
	case answered:
		return &DeliveryError{Cause: CauseRefused, Code: reply.Code}
	case timedOut:
		return &DeliveryError{Cause: CauseTimeout}
	case at == securing:
		return &DeliveryError{Cause: CauseInsecure}
	default:
		return &DeliveryError{Cause: CauseUnreachable}
	}
}
