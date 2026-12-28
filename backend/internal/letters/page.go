package letters

import (
	"fmt"
	htmltemplate "html/template"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

// page 两份版式用的数据。空的那几样信里就没有。
type page struct {
	Lang             string
	Font             htmltemplate.CSS
	Subject, Heading string
	// Preview 收件箱列表与锁屏通知里，标题后面那一小段。⛔ 设定码不放进来：它 24 小时内都有效，锁屏上谁都看得到
	Preview string
	IconURL string
	Lead    []run
	Button  *button
	// CodeHint 验证码前面那一句；CodeFirst、CodeRest 6 位验证码分成两段画，中间的空隙是样式，复制出来仍是连着的 6 位
	CodeHint, CodeFirst, CodeRest, CodeValid string
	Foot                                     string
}

type button struct{ Label, URL string }

// run 一段话里样子相同的一截。Style：空 = 普通，strong = 登录名，mono = 设定码。
type run struct{ Style, Text string }

func (c *Composer) page(l language, w wording, m messages.Message) page {
	p := page{Lang: l.tag, Font: l.font, Subject: w.subject, Heading: w.heading, IconURL: c.iconURL(), Foot: w.foot}
	lead, valid := w.lead, m.ValidFor
	switch {
	case w.button == "":
	case w.buttonPath != "":
		p.Button = &button{w.button, c.siteURL + w.buttonPath}
	case m.Link != "":
		p.Button, p.CodeHint, valid = &button{w.button, m.Link}, w.codeHint, m.LinkValidFor
	default:
		lead = w.leadWithoutLink
	}
	p.Lead = fill(lead, l.validFor(valid), m)
	p.Preview = w.heading
	if w.showCode {
		half := len(m.Code) / 2
		p.CodeFirst, p.CodeRest, p.CodeValid = m.Code[:half], m.Code[half:], l.validFor(m.ValidFor)
		p.Preview = m.Code + " · " + p.CodeValid
	}
	return p
}

// iconURL 信里的图片只有 https 的收信端才取得到；本机开发时不放，只剩文字。
func (c *Composer) iconURL() string {
	if !strings.HasPrefix(c.siteURL, "https://") {
		return ""
	}
	return c.siteURL + iconPath
}

// validFor 「多久之内有效」。时长取自内核，⛔ 不写死在文字里。
func (l language) validFor(d time.Duration) string {
	if hours, whole := wholeHours(d); whole {
		return fmt.Sprintf(l.onlyWithin, fmt.Sprintf(l.hours, hours))
	}
	return fmt.Sprintf(l.onlyWithin, fmt.Sprintf(l.minutes, int(d/time.Minute)))
}

// fill 把文字里的占位换成这封信的值，断成一截一截的。
func fill(text, valid string, m messages.Message) []run {
	values := map[string]run{
		"{valid}": {"", valid}, "{identifier}": {"strong", m.Identifier}, "{code}": {"mono", strings.Join(groupsOfFive(m.Code), " ")},
	}
	var runs []run
	for text != "" {
		start := strings.IndexByte(text, '{')
		end := strings.IndexByte(text, '}')
		if start < 0 || end < start {
			return append(runs, run{Text: text})
		}
		if start > 0 {
			runs = append(runs, run{Text: text[:start]})
		}
		runs, text = append(runs, values[text[start:end+1]]), text[end+1:]
	}
	return runs
}

// groupsOfFive 设定码五个字一组，好照着敲；剩下不够五个的并进最后一组。交上来时带着空格也认。
func groupsOfFive(code string) []string {
	const size = 5
	var groups []string
	for len(code) >= 2*size {
		groups, code = append(groups, code[:size]), code[size:]
	}
	return append(groups, code)
}
