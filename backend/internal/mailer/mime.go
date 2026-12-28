package mailer

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"strings"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"
)

// senderName 收件人看到的发件人。
const senderName = "Melete"

// compose 拼出一封完整的信：信头，加纯文本与 HTML 两份（没有 HTML 的种类只有纯文本）。
func compose(from string, m messages.Message, at time.Time) ([]byte, error) {
	recipient, err := mail.ParseAddress(m.To)
	if err != nil {
		return nil, fmt.Errorf("收件地址不合法") // ⛔ 不带原来的错误：里面有地址
	}
	domain := from[strings.LastIndexByte(from, '@')+1:]
	var out bytes.Buffer
	for _, header := range [][2]string{
		{"From", (&mail.Address{Name: senderName, Address: from}).String()},
		{"To", (&mail.Address{Address: recipient.Address}).String()},
		{"Subject", encodeHeader(m.Subject)},
		{"Date", at.Format(time.RFC1123Z)},
		{"Message-ID", fmt.Sprintf("<%s@%s>", strings.ToLower(rand.Text()), domain)},
		{"Content-Language", m.Locale},
		{"Auto-Submitted", "auto-generated"}, // 自动回复（休假、无法送达）不要回给它
		{"MIME-Version", "1.0"},
	} {
		fmt.Fprintf(&out, "%s: %s\r\n", header[0], header[1])
	}
	if m.HTML == "" {
		fmt.Fprintf(&out, "Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n%s", encodeBody(m.Text))
		return out.Bytes(), nil
	}
	parts := multipart.NewWriter(&out)
	fmt.Fprintf(&out, "Content-Type: multipart/alternative; boundary=%s\r\n\r\n", parts.Boundary())
	for _, part := range [][2]string{{"text/plain", m.Text}, {"text/html", m.HTML}} { // 越靠后的越优先显示
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type": {part[0] + "; charset=utf-8"}, "Content-Transfer-Encoding": {"base64"},
		})
		if err != nil {
			return nil, fmt.Errorf("拼信: %w", err)
		}
		if _, err := w.Write(encodeBody(part[1])); err != nil {
			return nil, fmt.Errorf("拼信: %w", err)
		}
	}
	if err := parts.Close(); err != nil {
		return nil, fmt.Errorf("拼信: %w", err)
	}
	return out.Bytes(), nil
}

// encodeHeader 非 ASCII 的标题编码；长的断成几行。换行先去掉，不能从标题里多出一个信头。
func encodeHeader(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	return strings.ReplaceAll(mime.BEncoding.Encode("utf-8", text), "?= =?", "?=\r\n =?")
}

// encodeBody 按 base64 编码，每行 76 个字符（RFC 2045 的上限）。
func encodeBody(text string) []byte {
	const line = 76
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	var out bytes.Buffer
	for len(encoded) > line {
		out.WriteString(encoded[:line] + "\r\n")
		encoded = encoded[line:]
	}
	out.WriteString(encoded + "\r\n")
	return out.Bytes()
}
