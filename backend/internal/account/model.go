package account

import "time"

// Account 是一个学习者账号，只带 melete 自己用得到的字段。
//
// 用户名 + 密码与第三方登录两种账号都在 users 表里，由 kind 区分；学习记录挂在账号编号上，与怎么登录无关。
type Account struct {
	// ID canonical UUID 文本。⚠️ 与库里的 BINARY(16) 之间的转换只能走
	// userid.Encode / DecodeID —— 编解码只有一处。
	ID           string
	Username     string
	PasswordHash *string
	// PasswordChangedAt 最近一次设口令的时刻；零值 = 没有口令，或没记过
	PasswordChangedAt time.Time
	Display           *string
	Status            int
}

// 账号状态。⛔ 零值不是可登录的那一侧：漏写、写坏时表现为登不进来，而不是放行。
const (
	StatusUnknown  = 0
	StatusActive   = 1
	StatusInactive = 2
	StatusBanned   = 3
)

// 账号种类（users.kind）：建号时写下，之后不变。
//
// 身份内核的第三方登录只看得见 KindThirdParty 的账号。⛔ 零值是「未知」、不属于任何一种 ——
// 建号的地方漏写时，结果是登不进来，而不是被当成某一种。
const (
	KindUnknown    = 0
	KindLocal      = 1 // 用户名 + 密码
	KindThirdParty = 2 // 经第三方登录建的
)

// CanLogin ⭐ 白名单，⛔ 不是黑名单。
// 写成 `!= StatusBanned` 会让新增的状态默认可登录 ——
// 一个同类系统实测栽过的缺陷正是这个形状。
func (a *Account) CanLogin() bool { return a != nil && a.Status == StatusActive }

// DisplayName 给界面一个总是可用的称呼。
func (a *Account) DisplayName() string {
	if a.Display != nil && *a.Display != "" {
		return *a.Display
	}
	if a.Username != "" {
		return a.Username
	}
	return "学习者"
}
