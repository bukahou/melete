package credentials

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
)

// 名字只用来显示：可以和别人一样，不能登录。注册、改名字、管理员建号共用这一套规则。
const (
	nameMinLength = 1
	nameMaxLength = 32
)

// ErrInvalidName 名字不合规则。
var ErrInvalidName = localaccount.NewError(localaccount.CodeInvalidRequest, "名字不合规则")

// tidyName 整理成存下来的样子（去首尾空白、换成 NFC）再核对：1 到 32 个字，至少有一个看得见的，
// 不能有换行、控制字符、改变文字方向的与看不见的字符 —— 它显示在别的文字旁边，会把那一行弄乱，或看着像没有名字。
func tidyName(raw string) (string, error) {
	name := norm.NFC.String(strings.TrimSpace(raw))
	if n := utf8.RuneCountInString(name); n < nameMinLength || n > nameMaxLength ||
		strings.ContainsFunc(name, unfitForName) || !strings.ContainsFunc(name, visible) {
		return "", ErrInvalidName
	}
	return name, nil
}

func unfitForName(r rune) bool {
	switch r {
	case '\u200c', '\u200d': // 有的文字、拼起来的表情要用它们
		return false
	case utf8.RuneError: // 送来的字节坏了
		return true
	default:
		return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point)
	}
}

func visible(r rune) bool { return unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S) }
