package mailer

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/melete/backend/internal/letters"
	"github.com/bukahou/melete/backend/internal/mailer/smtptest"
)

const (
	recipient = "reader+tag@example.test"
	site      = "https://web.example.test"
)

func configFor(server *smtptest.Server) SMTPConfig {
	return SMTPConfig{Host: server.Host, Port: server.Port, Username: smtptest.Username, Password: smtptest.Password, From: "noreply@example.test", Roots: server.Roots}
}

func newSender(cfg SMTPConfig) (*LetterSender, *bytes.Buffer) {
	return newRecordedSender(cfg, &deliveries{})
}

func newRecordedSender(cfg SMTPConfig, kept *deliveries) (*LetterSender, *bytes.Buffer) {
	var logs bytes.Buffer
	return NewLetterSender(cfg, site, kept, slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))), &logs
}

// deliveries 记在内存里的寄信记录；err 不是 nil 时记不进去。
type deliveries struct {
	kept []Delivery
	err  error
	// expired 记的时候 ctx 已经不能用了
	expired bool
}

func (d *deliveries) Record(ctx context.Context, one Delivery) error {
	d.expired = d.expired || ctx.Err() != nil
	d.kept = append(d.kept, one)
	return d.err
}

// 每封记一行：成的、没成的（说得出大类）；投递的时限到了也记得下来；记不进去不影响寄信。
func TestDeliveriesAreRecorded(t *testing.T) {
	server, kept := smtptest.New(t), &deliveries{}
	sender, logs := newRecordedSender(configFor(server), kept)
	if err := sender.SendMessage(bounded(t, 5*time.Second), recovery("ja")); err != nil {
		t.Fatal(err)
	}
	server.Next()
	server.Break(smtptest.RefuseRcpt)
	if err := sender.SendMessage(bounded(t, 5*time.Second), recovery("zh-CN")); err == nil {
		t.Fatal("对照：这封该寄不出去")
	}
	server.Break(smtptest.NoTrouble)
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sender.SendMessage(gone, recovery("zh-CN")); err == nil {
		t.Fatal("对照：时限到了该寄不出去")
	}
	want := []Delivery{
		{Letter: letters.KindOf(recovery("")), Locale: "ja"},
		{Letter: letters.KindOf(recovery("")), Locale: "zh-CN", Failure: CauseRefused},
		{Letter: letters.KindOf(recovery("")), Locale: "zh-CN", Failure: CauseTimeout},
	}
	if !slices.Equal(kept.kept, want) || kept.expired {
		t.Errorf("记下的是 %+v（记的时候已经过期：%v）", kept.kept, kept.expired)
	}
	kept.err = errors.New("库断了")
	if err := sender.SendMessage(bounded(t, 5*time.Second), recovery("ja")); err != nil {
		t.Errorf("记不进去把寄信也弄失败了：%v", err)
	}
	if server.Next(); !strings.Contains(logs.String(), "mail.record_failed") {
		t.Error("没记下来要留一条日志")
	}
}

// recovery 内核交来的一封找回信（内核自己的文字用一眼认得出的占位）。
func recovery(locale string) messages.Message {
	return messages.Message{
		Purpose: messages.PurposeRecoverPassword, To: recipient, Code: "731460", ValidFor: 10 * time.Minute, Locale: locale,
		Link: letters.RecoveryLink(site, "secret-token"), LinkValidFor: 24 * time.Hour, Subject: "kernel subject", Text: "kernel text",
	}
}

func bounded(t *testing.T, limit time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	t.Cleanup(cancel)
	return ctx
}

func TestLetterArrives(t *testing.T) {
	server := smtptest.New(t)
	sender, logs := newSender(configFor(server))
	for _, locale := range letters.Languages() {
		if err := sender.SendMessage(bounded(t, 5*time.Second), recovery(locale)); err != nil {
			t.Fatal(err)
		}
		got := server.Next()
		if got.To != recipient || got.EnvelopeFrom != "noreply@example.test" {
			t.Errorf("信封：从 %q 到 %q", got.EnvelopeFrom, got.To)
		}
		if from := got.Header.Get("From"); from != `"Melete" <noreply@example.test>` {
			t.Errorf("发件人 %q", from)
		}
		if got.Header.Get("To") != "<"+recipient+">" || got.Header.Get("Content-Language") != locale || got.Header.Get("Auto-Submitted") != "auto-generated" {
			t.Errorf("信头 %v", got.Header)
		}
		if when, err := got.Header.Date(); err != nil || time.Since(when) > time.Minute {
			t.Errorf("日期 %v %v", when, err)
		}
		if id := got.Header.Get("Message-ID"); !strings.HasSuffix(id, "@example.test>") || len(id) < 30 {
			t.Errorf("编号 %q", id)
		}
		if got.Subject != map[string]string{"zh-CN": "重设密码", "ja": "パスワードの再設定"}[locale] {
			t.Errorf("标题 %q", got.Subject)
		}
		for part, body := range map[string]string{"纯文本": got.Text, "HTML": got.HTML} {
			if !strings.Contains(body, "/auth/recovery#token=secret-token") || strings.Contains(body, "kernel text") {
				t.Errorf("%s 的%s：%s", locale, part, body)
			}
		}
	}
	if n := strings.Count(logs.String(), `"event":"mail.sent"`); n != 2 {
		t.Errorf("寄出两封，记了 %d 条", n)
	}
	holdsNoSecrets(t, logs.String())
}

func holdsNoSecrets(t *testing.T, logs string) {
	t.Helper()
	for _, secret := range []string{"731460", "secret-token", "reader", "example.test", smtptest.Password, "重设密码"} {
		if strings.Contains(logs, secret) {
			t.Errorf("日志里有 %q：%s", secret, logs)
		}
	}
	if !strings.Contains(logs, "code:recover_password") {
		t.Errorf("对照：日志里要说得出是哪种信：%s", logs)
	}
}

// 本站没写的种类用内核的文字，只有纯文本，照样寄得到。
func TestKernelTextArrives(t *testing.T) {
	server := smtptest.New(t)
	sender, _ := newSender(configFor(server))
	if err := sender.SendMessage(bounded(t, 5*time.Second), messages.Message{
		Notice: messages.NoticeSecondFactorEnabled, To: recipient, Locale: "ja", Subject: "[Melete] " + strings.Repeat("長い標題", 20) + "\r\nBcc: x@example.test", Text: "内核の文字\n.\n行頭の点",
	}); err != nil {
		t.Fatal(err)
	}
	got := server.Next()
	if got.HTML != "" || got.Text != "内核の文字\n.\n行頭の点" || !strings.HasSuffix(got.Subject, "長い標題 Bcc: x@example.test") {
		t.Errorf("标题 %q，正文 %q", got.Subject, got.Text)
	}
	if got.Header.Get("Bcc") != "" {
		t.Error("标题里的换行多出了一个信头")
	}
}

// 每一种毛病说得出是哪一类、停在服务器的哪个回答；服务器的回答里带着收件地址，⛔ 不能跟着进日志。
func TestFailuresAreNamed(t *testing.T) {
	server := smtptest.New(t)
	for _, tc := range []struct {
		trouble smtptest.Trouble
		cause   Cause
		code    int
		level   string
	}{
		{smtptest.NoEncryption, CauseInsecure, 0, "ERROR"},
		{smtptest.WrongPassword, CauseAuth, 535, "ERROR"},
		{smtptest.RefuseSender, CauseRefused, 554, "WARN"},
		{smtptest.RefuseRcpt, CauseRefused, 550, "WARN"},
		{smtptest.RefuseContent, CauseRefused, 554, "WARN"},
		{smtptest.HangUp, CauseUnreachable, 0, "WARN"},
		{smtptest.Hang, CauseTimeout, 0, "WARN"},
	} {
		server.Break(tc.trouble)
		sender, logs := newSender(configFor(server))
		start := time.Now()
		err := sender.SendMessage(bounded(t, 400*time.Millisecond), recovery("ja"))
		failed := new(DeliveryError)
		if !errors.As(err, &failed) || failed.Cause != tc.cause || failed.Code != tc.code {
			t.Errorf("%s：得到 %#v，期望 %s %d", tc.trouble, err, tc.cause, tc.code)
			continue
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%s：等了 %v", tc.trouble, took)
		}
		if !strings.Contains(logs.String(), `"level":"`+tc.level+`"`) || !strings.Contains(logs.String(), `"cause":"`+string(tc.cause)+`"`) {
			t.Errorf("%s：%s", tc.trouble, logs)
		}
		holdsNoSecrets(t, logs.String()+err.Error())
	}
	if len(server.Letters()) != 0 {
		t.Error("没寄出去的却收到了")
	}
	server.Break(smtptest.RudeGoodbye) // 信已经收下了，告别时出错不算没寄出去
	sender, _ := newSender(configFor(server))
	if err := sender.SendMessage(bounded(t, 5*time.Second), recovery("ja")); err != nil {
		t.Errorf("服务器收下了却说没寄出去：%v", err)
	}
	server.Next()
}

// 认不得的证书、没人听的端口；取消时马上断开，不等到期限。
func TestConnectionTrouble(t *testing.T) {
	server := smtptest.New(t)
	untrusted := configFor(server)
	untrusted.Roots = nil
	nobody := configFor(server)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody.Port = listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	for label, tc := range map[string]struct {
		cfg   SMTPConfig
		cause Cause
	}{"证书不对": {untrusted, CauseInsecure}, "没人听": {nobody, CauseUnreachable}} {
		sender, _ := newSender(tc.cfg)
		failed := new(DeliveryError)
		if err := sender.SendMessage(bounded(t, 5*time.Second), recovery("ja")); !errors.As(err, &failed) || failed.Cause != tc.cause {
			t.Errorf("%s：%v", label, err)
		}
	}
	server.Break(smtptest.Hang)
	sender, _ := newSender(configFor(server))
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	if err := sender.SendMessage(ctx, recovery("ja")); err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("取消之后 %v 才停：%v", time.Since(start), err)
	}
}

func TestValidFrom(t *testing.T) {
	for address, want := range map[string]bool{
		"noreply@example.test": true, "Melete <noreply@example.test>": false, "<noreply@example.test>": false, "noreply": false, "": false, "a@b\r\nBcc: c@d": false,
	} {
		if ValidFrom(address) != want {
			t.Errorf("%q：期望 %v", address, want)
		}
	}
}
