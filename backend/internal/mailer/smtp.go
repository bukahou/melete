// Package mailer 把身份内核交出来的信投递出去：换上本站的文字与版式（letters），再经 SMTP 寄。
//
// 什么时候寄、寄给谁、码是什么都在内核；内核在请求之外调它，失败不重发。
// ⛔ 正文、标题、验证码、链接、收件地址都不进日志与错误。
package mailer

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

// SMTPConfig 发信服务器。
type SMTPConfig struct {
	Host string
	// Port 用 STARTTLS 的那个端口（通常 587）
	Port               int
	Username, Password string
	// From 发件地址；显示的名字固定是 senderName
	From string
	// Roots 认哪些证书；nil = 系统自带的（线上都用它），测试里换成认得测试证书的
	Roots *x509.CertPool
}

// smtpSender 用 SMTP 寄。每封新开一条连接：一天没几封，不值得养连接池。
type smtpSender struct{ cfg SMTPConfig }

// SendMessage 寄一封。没寄出去时返回 *DeliveryError。ctx 到期就断开。
func (s smtpSender) SendMessage(ctx context.Context, m messages.Message) error {
	content, err := compose(s.cfg.From, m, time.Now())
	if err != nil {
		return err
	}
	at, err := s.deliver(ctx, m.To, content)
	if err != nil {
		return classify(ctx, at, err)
	}
	return nil
}

var errNoSTARTTLS = errors.New("发信服务器不支持 STARTTLS")

// deliver 走完一次 SMTP 对话，返回停在哪一步。服务器收下正文就算寄出去了，之后告别时出的错不管。
func (s smtpSender) deliver(ctx context.Context, to string, content []byte) (stage, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port)))
	if err != nil {
		return connecting, err
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })() // 取消时立刻断开，不等到期限

	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return connecting, err
	}
	// ⛔ 不支持加密就不寄：口令与验证码会明文过网
	if ok, _ := c.Extension("STARTTLS"); !ok {
		return securing, errNoSTARTTLS
	}
	if err := c.StartTLS(&tls.Config{ServerName: s.cfg.Host, RootCAs: s.cfg.Roots, MinVersion: tls.VersionTLS12}); err != nil {
		return securing, err
	}
	if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
		return authenticating, err
	}
	if err := c.Mail(s.cfg.From); err != nil {
		return delivering, err
	}
	if err := c.Rcpt(to); err != nil {
		return delivering, err
	}
	body, err := c.Data()
	if err != nil {
		return delivering, err
	}
	if _, err := body.Write(content); err != nil {
		return delivering, err
	}
	if err := body.Close(); err != nil {
		return delivering, err
	}
	_ = c.Quit()
	return delivering, nil
}

// ValidFrom 发件地址能不能用：只写地址，不带显示的名字。
func ValidFrom(address string) bool {
	parsed, err := mail.ParseAddress(address)
	return err == nil && parsed.Name == "" && parsed.Address == address
}
