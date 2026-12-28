package letters

import (
	"context"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

const site = "https://web.example.test"

// kernelText 退回内核自带文字的种类：有的这一批的流程就会寄（设好第一个密码、找回完成、管理员发起了重置），其余现在寄不出来。
var kernelText = []Kind{
	codeFor(messages.PurposeConfirmIdentity), codeFor(messages.PurposeConfirmEmailChange), codeFor(messages.PurposeSignIn),
	noticeOf(messages.NoticePasswordSet), noticeOf(messages.NoticeRecoveryCompleted), noticeOf(messages.NoticeSetupIssued),
	noticeOf(messages.NoticeAccountDeleted), noticeOf(messages.NoticeSecondFactorEnabled), noticeOf(messages.NoticeSecondFactorDisabled),
	noticeOf(messages.NoticeSecondFactorReset), noticeOf(messages.NoticeRecoveryCodesRegenerated),
	noticeOf(messages.NoticePasskeyAdded), noticeOf(messages.NoticePasskeyRemoved),
}

// sample 内核会交来的一封信。用户名里带着要转义的字。
func sample(k Kind) messages.Message {
	m := messages.Message{Purpose: k.purpose, Notice: k.notice, To: "someone@example.test"}
	switch k {
	case codeFor(messages.PurposeSetupPassword):
		m.Code, m.ValidFor, m.Identifier = "ABCDEFGHJKMNPQRSTVWXYZ2345", 24*time.Hour, `<i>a&b</i>`
	case codeFor(messages.PurposeRecoverPassword):
		m.Code, m.ValidFor = "731460", 10*time.Minute
		m.Link, m.LinkValidFor = RecoveryLink(site, "sample-token"), 24*time.Hour
	case noticeOf(messages.NoticeEmailChanged):
		m.NewAddress = "new@example.test"
	default:
		if k.notice == "" {
			m.Code, m.ValidFor = "482913", 10*time.Minute
		}
	}
	return m
}

func allKinds() []Kind {
	kinds := []Kind{codeFor(PurposePasswordChange)}
	for _, p := range messages.AllPurposes() {
		kinds = append(kinds, codeFor(p))
	}
	for _, n := range messages.AllNotices() {
		kinds = append(kinds, noticeOf(n))
	}
	return kinds
}

// render 走真的那条路：内核先按自己的模板渲染，本站再换上自己的。
func render(t *testing.T, k Kind, locale string) messages.Message {
	t.Helper()
	m := sample(k)
	m.Locale = locale
	kernelKind := m
	if k.purpose == PurposePasswordChange { // 内核眼里它是找回
		kernelKind.Purpose = messages.PurposeRecoverPassword
	}
	catalog, err := messages.DefaultCatalog(messages.CatalogOptions{})
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := catalog.Render(kernelKind)
	if err != nil {
		t.Fatal(err)
	}
	rendered.Purpose = m.Purpose
	out, err := NewComposer(site).Compose(rendered)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var (
	tags        = regexp.MustCompile(`(?s)<style>.*?</style>|<[^>]*>`)
	unfilled    = regexp.MustCompile(`[{}]|%!|<no value>|undefined`)
	otherLocale = map[string]*regexp.Regexp{"zh-CN": regexp.MustCompile(`[ぁ-んァ-ン]`), "ja": regexp.MustCompile(`[们这还发设码]`)}
)

// visible HTML 里人看得到的字（不含样式）。
func visible(source string) string { return html.UnescapeString(tags.ReplaceAllString(source, "")) }

// 内核会寄的每一种 × 每种语言都寄得出：标题、纯文本不空；本站写了的另有 HTML，没有漏填的占位，两种语言没混。
// 一种信要么本站写了，要么在 kernelText 里 —— 内核加了新的种类，这里会红，逼人表态。
func TestEveryKindRendersInEveryLanguage(t *testing.T) {
	falling := map[Kind]bool{}
	for _, k := range kernelText {
		falling[k] = true
	}
	for _, locale := range Languages() {
		ours := 0
		for _, k := range allKinds() {
			m := render(t, k, locale)
			label := locale + " " + k.String()
			if m.Subject == "" || strings.TrimSpace(m.Text) == "" {
				t.Errorf("%s：标题 %q，正文 %q", label, m.Subject, m.Text)
			}
			if written := m.HTML != ""; written == falling[k] {
				t.Errorf("%s：本站写了 = %v，登记为用内核的文字 = %v", label, written, falling[k])
				continue
			}
			if m.HTML == "" {
				continue
			}
			ours++
			shown := visible(m.HTML)
			for part, text := range map[string]string{"标题": m.Subject, "纯文本": m.Text, "HTML": strings.ReplaceAll(shown, sample(k).Identifier, "")} {
				if unfilled.MatchString(text) || strings.Contains(text, "  。") {
					t.Errorf("%s 的%s有没填上的：%s", label, part, text)
				}
				if otherLocale[locale].MatchString(text) {
					t.Errorf("%s 的%s混进了另一种语言：%s", label, part, text)
				}
			}
			w := languages[locale].letters[k]
			for part, want := range map[string]string{"大标题": w.heading, "页脚": w.foot, "按钮": w.button} {
				if want == "" && part != "按钮" {
					t.Errorf("%s 没有%s", label, part)
				}
				if !strings.Contains(shown, want) || !strings.Contains(m.Text, want) {
					t.Errorf("%s 的信里没有%s", label, part)
				}
			}
		}
		if ours != 8 || len(languages[locale].letters) != 8 {
			t.Errorf("%s 写了 %d 种，渲染出 %d 种，期望 8 种", locale, len(languages[locale].letters), ours)
		}
	}
}

// 两种语言的同一种信有同样的几样东西：漏写一样，信里就少一块，而不会报错。
func TestLanguagesHaveTheSameParts(t *testing.T) {
	parts := func(w wording) string {
		var b strings.Builder
		for _, has := range []bool{w.lead != "", w.button != "", w.leadWithoutLink != "", w.codeHint != "", w.showCode, strings.Contains(w.lead, "{valid}"), strings.Contains(w.lead, "{code}"), strings.Contains(w.lead, "{identifier}")} {
			b.WriteString(map[bool]string{true: "1", false: "0"}[has])
		}
		return b.String() + w.buttonPath
	}
	for k, w := range chinese.letters {
		if got := parts(japanese.letters[k]); got != parts(w) {
			t.Errorf("%s：日文 %s，中文 %s", k, got, parts(w))
		}
	}
}

// 验证码、设定码、链接、登录名原样在信里；登录名里的 < 与 & 转义过。
func TestValuesReachTheReader(t *testing.T) {
	for _, locale := range Languages() {
		register := render(t, codeFor(messages.PurposeRegister), locale)
		if !strings.Contains(visible(register.HTML), "482913") || !strings.Contains(register.Text, "482913") {
			t.Errorf("%s：注册信里的验证码不是连着的 6 位", locale)
		}
		recovery := render(t, codeFor(messages.PurposeRecoverPassword), locale)
		link := RecoveryLink(site, "sample-token")
		if link != "https://web.example.test/auth/recovery#token=sample-token" {
			t.Fatalf("链接 %s", link)
		}
		if !strings.Contains(recovery.HTML, `href="`+link+`"`) || !strings.Contains(recovery.Text, link) || !strings.Contains(recovery.Text, "731460") {
			t.Errorf("%s：找回信里要有链接与验证码\n%s", locale, recovery.Text)
		}
		setup := render(t, codeFor(messages.PurposeSetupPassword), locale)
		for _, body := range []string{visible(setup.HTML), setup.Text} {
			if !strings.Contains(body, "ABCDE FGHJK MNPQR STVWX YZ2345") || !strings.Contains(body, `<i>a&b</i>`) {
				t.Errorf("%s：设定信里要有设定码与登录名\n%s", locale, body)
			}
		}
		if strings.Contains(setup.HTML, "<i>") || !strings.Contains(setup.HTML, "&lt;i&gt;a&amp;b&lt;/i&gt;") {
			t.Errorf("%s：登录名没有转义", locale)
		}
		if preview := setup.HTML[strings.Index(setup.HTML, "display:none"):strings.Index(setup.HTML, "<table")]; strings.Contains(preview, "ABCDE") {
			t.Errorf("%s：设定码进了锁屏上看得到的那一段", locale)
		}
		if !strings.Contains(setup.HTML, `href="`+site+`/auth/setup"`) {
			t.Errorf("%s：设定信的按钮去错了", locale)
		}
		if existing := render(t, noticeOf(messages.NoticeExistingAccount), locale); !strings.Contains(existing.HTML, `href="`+site+`/auth/login"`) {
			t.Errorf("%s：「已有账号」的按钮去错了", locale)
		}
	}
}

// 有效时长跟着内核给的值走；找回信里链接与验证码各说各的。
func TestDurationsComeFromTheMessage(t *testing.T) {
	compose := func(m messages.Message) string {
		out, err := NewComposer(site).Compose(m)
		if err != nil {
			t.Fatal(err)
		}
		return out.Text
	}
	m := sample(codeFor(messages.PurposeRecoverPassword))
	m.ValidFor, m.LinkValidFor = 7*time.Minute, 36*time.Hour
	for locale, want := range map[string][2]string{"zh-CN": {"7 分钟内有效", "36 小时内有效"}, "ja": {"7 分間有効", "36 時間有効"}} {
		m.Locale = locale
		if body := compose(m); !strings.Contains(body, want[0]) || !strings.Contains(body, want[1]) {
			t.Errorf("%s 里没有 %v：\n%s", locale, want, body)
		}
	}
	m.Locale, m.Link = "zh-CN", ""
	if body := compose(m); strings.Contains(body, "按钮") || strings.Contains(body, "http") || !strings.Contains(body, "7 分钟内有效") {
		t.Errorf("没有链接的找回信不该提到按钮：\n%s", body)
	}
}

// 本站没写的语言、不认识的种类原样交还，⛔ 不报错：报错的话信就寄不出去了。
func TestUnwrittenIsLeftAlone(t *testing.T) {
	for _, m := range []messages.Message{
		{Purpose: messages.PurposeRegister, Locale: "en", Subject: "s", Text: "t"},
		{Purpose: "added_later", Locale: "ja", Subject: "s", Text: "t"},
	} {
		if out, err := NewComposer(site).Compose(m); err != nil || out != m {
			t.Errorf("%+v → %+v %v", m, out, err)
		}
	}
	for in, want := range map[string]string{"ja": "ja", "zh": "zh-CN", "en": "zh-CN", "": "zh-CN"} {
		if got := LanguageFor(in); got != want {
			t.Errorf("界面 %q，信用 %q，期望 %q", in, got, want)
		}
	}
}

func TestIconNeedsHTTPS(t *testing.T) {
	m := sample(codeFor(messages.PurposeRegister))
	m.Locale = "zh-CN"
	for base, want := range map[string]bool{site: true, "http://localhost:3000": false} {
		out, _ := NewComposer(base).Compose(m)
		if strings.Contains(out.HTML, "<img") != want || !strings.Contains(visible(out.HTML), "Melete") {
			t.Errorf("%s：有图标 = %v，期望 %v；「Melete」总要在", base, !want, want)
		}
	}
	if out, _ := NewComposer(site).Compose(m); !strings.Contains(out.HTML, `src="`+site+iconPath+`"`) {
		t.Error("图标的地址不对")
	}
}

// 登录着的人改密码：找回的码换成改密码的、不带链接；「找回完成」换成「密码已更改」；别的信不受影响。
func TestPasswordChangeLetters(t *testing.T) {
	changing := ForPasswordChange(context.Background())
	code := Actual(changing, sample(codeFor(messages.PurposeRecoverPassword)))
	if KindOf(code) != codeFor(PurposePasswordChange) || code.Link != "" || code.Code != "731460" {
		t.Errorf("%+v", code)
	}
	if done := Actual(changing, messages.Message{Notice: messages.NoticeRecoveryCompleted}); done.Notice != messages.NoticePasswordChanged {
		t.Errorf("%+v", done)
	}
	for _, m := range []messages.Message{{Purpose: messages.PurposeRegister}, {Notice: messages.NoticeEmailChanged}} {
		if got := Actual(changing, m); got != m {
			t.Errorf("%+v → %+v", m, got)
		}
	}
	if m := sample(codeFor(messages.PurposeRecoverPassword)); Actual(context.Background(), m) != m {
		t.Error("真的找回被换掉了")
	}
}

// 把每封信写成文件，给人在浏览器里看：MELETE_LETTERS_OUT=<目录> go test ./internal/letters -run TestWriteLetters
func TestWriteLetters(t *testing.T) {
	dir := os.Getenv("MELETE_LETTERS_OUT")
	if dir == "" {
		t.Skip("没给 MELETE_LETTERS_OUT")
	}
	base := os.Getenv("MELETE_LETTERS_SITE")
	for _, locale := range Languages() {
		for k := range languages[locale].letters {
			m := sample(k)
			m.Locale = locale
			if m.Identifier != "" {
				m.Identifier = "aoi.k"
			}
			out, err := NewComposer(base).Compose(m)
			if err != nil {
				t.Fatal(err)
			}
			name := strings.NewReplacer(":", "-").Replace(k.String()) + "." + locale
			for ext, body := range map[string]string{".html": out.HTML, ".txt": out.Subject + "\n\n" + out.Text} {
				if err := os.WriteFile(filepath.Join(dir, name+ext), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
