package letters

import (
	htmltemplate "html/template"
	"time"
)

// wording 一种信在一种语言里的文字。写了哪几样，信里就有哪几样；从上到下的次序由版式定。
//
// lead 里可以写三个占位：{valid} 多久之内有效，{identifier} 登录用的邮箱，{code} 设定码。
type wording struct {
	subject string
	heading string
	lead    string
	// button 按钮上的字；buttonPath 它去网页的哪一页，空 = 用内核给的链接（只有找回的信有）
	button, buttonPath string
	// leadWithoutLink、codeHint 只有找回的信有：内核没给链接时换成的那一段；按钮打不开时怎么办，后面接验证码
	leadWithoutLink, codeHint string
	// showCode 正文下面有一块大号的 6 位验证码
	showCode bool
	foot     string
}

// language 一种语言：每种信的文字，与共用的说法。
type language struct {
	tag  string
	font htmltemplate.CSS
	// minutes、hours 多久之内（%d 是数字）；onlyWithin 把它说成一整句「多久之内有效」
	minutes, hours, onlyWithin string
	letters                    map[Kind]wording
}

// languages 键是身份内核的语言标签。
var languages = map[string]language{chinese.tag: chinese, japanese.tag: japanese}

// Japanese 日文的语言标签，LanguageFor 可能给的两个之一；另一个是中文。
const Japanese = "ja"

// Languages 本站写了哪几种语言的信。
func Languages() []string { return []string{chinese.tag, japanese.tag} }

// LanguageFor 界面用哪种语言，信就用哪种；没说、或说的那种没写信的，用中文（与界面的缺省相同）。
func LanguageFor(locale string) string {
	if locale == Japanese {
		return Japanese
	}
	return chinese.tag
}

// wholeHours 正好是整小时时给出小时数，不然按分钟说。
func wholeHours(d time.Duration) (hours int, whole bool) {
	return int(d / time.Hour), d >= time.Hour && d%time.Hour == 0
}
