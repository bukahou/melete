// Package letters 本站寄出的信：每一种信的文字（中、日）与版式。
//
// 什么时候寄、寄给谁、验证码与链接是什么都由身份内核定；这里拿它给的结构化字段重写标题、纯文本与 HTML。
// 版式只有一份（layout.html、layout.txt），两种语言只换文字（wording_*.go）。
package letters

import (
	"bytes"
	_ "embed"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

var (
	//go:embed layout.html
	htmlSource string
	//go:embed layout.txt
	textSource string

	htmlLayout = htmltemplate.Must(htmltemplate.New("layout.html").Option("missingkey=error").Parse(htmlSource))
	textLayout = texttemplate.Must(texttemplate.New("layout.txt").Option("missingkey=error").Parse(textSource))
)

// 信里的按钮指向网页上的哪一页，接在网站地址后面。⚠️ 网页改了这几页的地址，这里要一起改。
const (
	signInPath   = "/auth/login"
	setupPath    = "/auth/setup"
	recoveryPath = "/auth/recovery"
	// iconPath 信头的图标：网页上不用登录就打得开的那一个
	iconPath = "/apple-icon.png"
)

// RecoveryLink 找回信里的链接。随机串放在 # 后面：浏览器不把它发给服务器，访问日志里就不会有。
//
// siteURL ⛔ 只取自配置，不取自请求的 Host：那是申请的人随便写的，本人点开就把随机串交给了他。
func RecoveryLink(siteURL, token string) string { return siteURL + recoveryPath + "#token=" + token }

// SetupURL 凭设定码设密码的那一页，⛔ 不带设定码与登录名：网址会进日志与浏览记录。
func SetupURL(siteURL string) string { return siteURL + setupPath }

// SpacedCode 设定码五个字一组，信里与管理页上同一种写法。
func SpacedCode(code string) string { return strings.Join(groupsOfFive(code), " ") }

// Composer 按本站的文字与版式写信。
type Composer struct{ siteURL string }

// NewComposer 构造。siteURL 是网站的地址，不带末尾的 /。
func NewComposer(siteURL string) *Composer { return &Composer{siteURL: siteURL} }

// Compose 换上本站的标题、纯文本与 HTML，其余字段不动。本站没写的种类与语言原样返回（内核自带的文字，只有纯文本）。
func (c *Composer) Compose(m messages.Message) (messages.Message, error) {
	l, ok := languages[m.Locale]
	if !ok {
		return m, nil
	}
	w, ok := l.letters[KindOf(m)]
	if !ok {
		return m, nil
	}
	p := c.page(l, w, m)
	var htmlBody, textBody bytes.Buffer
	if err := htmlLayout.Execute(&htmlBody, p); err != nil {
		return m, fmt.Errorf("套信的 HTML 版式: %w", err)
	}
	if err := textLayout.Execute(&textBody, p); err != nil {
		return m, fmt.Errorf("套信的纯文本版式: %w", err)
	}
	m.Subject, m.HTML, m.Text = w.subject, htmlBody.String(), strings.TrimSpace(textBody.String())+"\n"
	return m, nil
}

// Kind 一种信：发码的看用途，通知看种类（通知里的用途只是触发它的流程）。
type Kind struct {
	purpose messages.Purpose
	notice  messages.Notice
}

func codeFor(p messages.Purpose) Kind { return Kind{purpose: p} }
func noticeOf(n messages.Notice) Kind { return Kind{notice: n} }

// String 给日志用的名字，如 code:register、notice:email_changed。
func (k Kind) String() string {
	if k.notice != "" {
		return "notice:" + string(k.notice)
	}
	return "code:" + string(k.purpose)
}

// KindOf m 是哪一种信。
func KindOf(m messages.Message) Kind {
	if m.Notice != "" {
		return noticeOf(m.Notice)
	}
	return codeFor(m.Purpose)
}
