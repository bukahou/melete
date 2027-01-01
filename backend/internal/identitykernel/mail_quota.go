package identitykernel

import (
	"context"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

// MailShare 一封验证码的信算在哪一份全站名额里。两份互不相干。
type MailShare string

const (
	// AnyAddressMail 没另说的：注册与验证邮箱。收信的地址是人随便填的，寄多了退信会连累发信账号，全站上限主要防这一份
	AnyAddressMail MailShare = ""
	// OwnAddressMail 找回与改密码：只寄到账号上验证过的邮箱，不会退信
	OwnAddressMail MailShare = "own_address"
)

type mailShareKey struct{}

// WithMailShare 在返回的 ctx 上发的验证码算在 share 里。内核的计数存储只见得到键、见不到是哪种信，由这里带过去。
func WithMailShare(ctx context.Context, share MailShare) context.Context {
	return context.WithValue(ctx, mailShareKey{}, share)
}

// mailQuota 发信的计数存储，把「全站每小时几封」分成两份，各有各的上限。
//
// 内核只有一份全站合计、一个上限。不分开的话，有人拿乱填的邮箱把注册刷满，忘了密码的人这一小时也收不到信。做法：
//   - 两份计在各自的键上；
//   - 内核的上限取两份里大的那个（limit），上限小的那一份，交给内核的次数多报两者之差 —— 刚好在它自己的上限处被拒。
type mailQuota struct {
	localaccount.CounterStore
	// anyAddress 注册与验证邮箱那一份每小时最多几封；limit 是交给内核的上限，也就是找回与改密码那一份的
	anyAddress, limit int
}

// newMailQuota anyAddress 大于内核的缺省时，两份都用 anyAddress。
func newMailQuota(store localaccount.CounterStore, anyAddress int) mailQuota {
	return mailQuota{CounterStore: store, anyAddress: anyAddress, limit: max(anyAddress, localaccount.DefaultPolicy().Send.Global.Limit)}
}

// window 交给内核的全站上限。
func (q mailQuota) window() localaccount.SendWindow {
	return localaccount.SendWindow{Limit: q.limit, Window: time.Hour}
}

func (q mailQuota) PeekCounter(ctx context.Context, dim localaccount.CounterDimension, key string) (localaccount.CounterState, error) {
	stored, extra := q.shareOf(ctx, dim, key)
	state, err := q.CounterStore.PeekCounter(ctx, dim, stored)
	return overstate(state, extra), err
}

func (q mailQuota) BumpCounter(ctx context.Context, dim localaccount.CounterDimension, key string, now time.Time, decay localaccount.CounterDecay) (localaccount.CounterState, error) {
	stored, extra := q.shareOf(ctx, dim, key)
	state, err := q.CounterStore.BumpCounter(ctx, dim, stored, now, decay)
	return overstate(state, extra), err
}

func (q mailQuota) ResetCounter(ctx context.Context, dim localaccount.CounterDimension, key string) error {
	stored, _ := q.shareOf(ctx, dim, key)
	return q.CounterStore.ResetCounter(ctx, dim, stored)
}

// shareOf 这一次记在哪个键上、交给内核时多报几次。只动全站那一维，按地址、按来源的照旧。
func (q mailQuota) shareOf(ctx context.Context, dim localaccount.CounterDimension, key string) (stored string, extra int) {
	if dim != localaccount.CounterSendGlobal {
		return key, 0
	}
	if share, _ := ctx.Value(mailShareKey{}).(MailShare); share != AnyAddressMail {
		return string(share) + ":" + key, 0
	}
	return key, q.limit - q.anyAddress
}

// overstate 一次都没有的不多报：0 次在内核里是「这个窗口还没开始」。
func overstate(state localaccount.CounterState, extra int) localaccount.CounterState {
	if state.Count > 0 {
		state.Count += extra
	}
	return state
}
