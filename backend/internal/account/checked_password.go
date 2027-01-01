package account

import "context"

// CheckedPassword 一次密码登录核对的是哪一份口令。
//
// 身份内核交出登录结果之前读一次口令、与核对过的那一份比，之后就不再看了；而会话是本应用自己写的，写进去之前口令还可能换掉。
// 内核的结果里不带这一份，所以由存储记下它【最后一次】交出去的那一份 —— 就是内核最后比对的那一份 —— 写完会话再比一次。
//
// ⛔ 比哈希，不比改口令的时刻：时刻只到秒，同一秒里先改口令再登录的人会被误拒，正好在这一秒里抢先的又会被放过。
type CheckedPassword struct {
	accountID, hash string
}

type checkedPasswordKey struct{}

// WatchPassword 在返回的 ctx 上做的密码登录，核对的那一份口令记在 checked 里。一次登录用一个，不能共用。
func WatchPassword(ctx context.Context) (watched context.Context, checked *CheckedPassword) {
	checked = &CheckedPassword{}
	return context.WithValue(ctx, checkedPasswordKey{}, checked), checked
}

func noteCheckedPassword(ctx context.Context, accountID, hash string) {
	if checked, ok := ctx.Value(checkedPasswordKey{}).(*CheckedPassword); ok {
		*checked = CheckedPassword{accountID: accountID, hash: hash}
	}
}

// IsCurrent a 现在存着的还是不是那一份。没有口令（被去掉了，或登录时根本没读过）算不是。
func (c *CheckedPassword) IsCurrent(a *Account) bool {
	return c.hash != "" && c.accountID == a.ID && a.PasswordHash != nil && c.hash == *a.PasswordHash
}
