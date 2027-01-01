// Package smtptest 测试用的收信端：一台真的走 STARTTLS 与登录的 SMTP 服务器，收下的信留着给测试读。
package smtptest

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"
)

// Username、Password 这台服务器认的发信账号。
const (
	Username = "smtp-user"
	Password = "smtp-pass-not-real"
)

// Trouble 让服务器在某一步出毛病。
type Trouble string

const (
	NoTrouble     Trouble = ""
	NoEncryption  Trouble = "no_starttls"
	WrongPassword Trouble = "auth"
	RefuseSender  Trouble = "mail_from"
	RefuseRcpt    Trouble = "rcpt"
	RefuseContent Trouble = "data"
	Hang          Trouble = "hang"     // 收下连接之后不说话
	HangUp        Trouble = "hang_up"  // 收下连接就断开
	RudeGoodbye   Trouble = "rude_bye" // 收下信之后，告别时直接断开
)

// Letter 收下的一封信。
type Letter struct {
	// EnvelopeFrom、To 信封上的（MAIL FROM、RCPT TO）
	EnvelopeFrom, To string
	Header           mail.Header
	Subject          string
	Text, HTML       string
	Raw              string
}

// Server 收信端。
type Server struct {
	Host string
	Port int
	// Roots 认得它的证书
	Roots *x509.CertPool

	t       testing.TB
	tls     *tls.Config
	mu      sync.Mutex
	trouble Trouble
	letters []Letter
	read    int // Next 已经交出去几封
	arrived chan struct{}
}

// New 起一台，测试结束时关掉。
func New(t testing.TB) *Server {
	t.Helper()
	certs := httptest.NewTLSServer(http.NotFoundHandler()) // 只借它的证书（认 127.0.0.1）
	certs.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{
		Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Roots: x509.NewCertPool(),
		t: t, tls: &tls.Config{Certificates: certs.TLS.Certificates}, arrived: make(chan struct{}, 1000),
	}
	s.Roots.AddCert(certs.Certificate())
	done := make(chan struct{})
	t.Cleanup(func() { close(done); _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				s.talk(conn, done)
			}()
		}
	}()
	return s
}

// Break 从现在起出这种毛病；NoTrouble = 好了。
func (s *Server) Break(how Trouble) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trouble = how
}

func (s *Server) broken(how Trouble) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.trouble == how
}

func (s *Server) talk(conn net.Conn, done <-chan struct{}) {
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	switch {
	case s.broken(Hang):
		<-done
		return
	case s.broken(HangUp):
		return
	}
	reader := bufio.NewReader(conn)
	var out io.Writer = conn
	say := func(line string) { _, _ = fmt.Fprintf(out, "%s\r\n", line) }
	say("220 smtptest")
	encrypted, signedIn := false, false
	var letter Letter
	for {
		raw, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line := strings.TrimRight(raw, "\r\n")
		verb, _, _ := strings.Cut(strings.ToUpper(line), " ")
		switch {
		case verb == "EHLO" || verb == "HELO":
			say("250-smtptest")
			if !encrypted && !s.broken(NoEncryption) {
				say("250-STARTTLS")
			}
			say("250 AUTH PLAIN")
		case verb == "STARTTLS":
			say("220 go")
			secured := tls.Server(conn, s.tls)
			if secured.Handshake() != nil {
				return
			}
			reader, out, encrypted = bufio.NewReader(secured), secured, true
		case verb == "AUTH":
			want := base64.StdEncoding.EncodeToString([]byte("\x00" + Username + "\x00" + Password))
			if signedIn = encrypted && line == "AUTH PLAIN "+want && !s.broken(WrongPassword); signedIn {
				say("235 ok")
			} else {
				say("535 Authentication Credentials Invalid")
			}
		case !signedIn && verb != "QUIT":
			say("530 Authentication required")
		case verb == "MAIL":
			if s.broken(RefuseSender) {
				say("554 Message rejected: Email address is not verified: " + address(line))
				continue
			}
			letter = Letter{EnvelopeFrom: address(line)}
			say("250 ok")
		case verb == "RCPT":
			if s.broken(RefuseRcpt) {
				say("550 5.1.1 <" + address(line) + "> user unknown")
				continue
			}
			letter.To = address(line)
			say("250 ok")
		case verb == "DATA":
			say("354 go")
			content, err := readContent(reader)
			if err != nil {
				return
			}
			if s.broken(RefuseContent) {
				say("554 Transaction failed for " + letter.To)
				continue
			}
			s.keep(letter, content)
			say("250 ok")
		case verb == "QUIT":
			if s.broken(RudeGoodbye) {
				return
			}
			say("221 bye")
			return
		default:
			say("500 what")
		}
	}
}

func address(line string) string {
	_, rest, _ := strings.Cut(line, "<")
	inner, _, _ := strings.Cut(rest, ">")
	return inner
}

func readContent(r *bufio.Reader) (string, error) {
	var b strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return "", err
		}
		if line == ".\r\n" {
			return b.String(), nil
		}
		b.WriteString(strings.TrimPrefix(line, "."))
	}
}

func (s *Server) keep(letter Letter, content string) {
	letter.Raw = content
	message, err := mail.ReadMessage(strings.NewReader(content))
	if err != nil {
		s.t.Errorf("收到的信读不懂: %v", err)
		return
	}
	letter.Header = message.Header
	if letter.Subject, err = new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject")); err != nil {
		s.t.Errorf("标题读不懂: %v", err)
	}
	kind, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		s.t.Errorf("正文的类型读不懂: %v", err)
	}
	if kind == "multipart/alternative" {
		parts := multipart.NewReader(message.Body, params["boundary"])
		for {
			part, err := parts.NextPart()
			if err != nil {
				break
			}
			body := decodeBody(s.t, part)
			if strings.HasPrefix(part.Header.Get("Content-Type"), "text/html") {
				letter.HTML = body
			} else {
				letter.Text = body
			}
		}
	} else {
		letter.Text = decodeBody(s.t, message.Body)
	}
	s.mu.Lock()
	s.letters = append(s.letters, letter)
	s.mu.Unlock()
	s.arrived <- struct{}{}
}

func decodeBody(t testing.TB, encoded io.Reader) string {
	raw, err := io.ReadAll(encoded)
	if err != nil {
		t.Errorf("正文读不出: %v", err)
	}
	for _, line := range bytes.Split(raw, []byte("\r\n")) {
		if len(line) > 76 {
			t.Errorf("正文有一行 %d 个字符，上限 76", len(line))
		}
	}
	body, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(string(raw), "\r\n", ""))
	if err != nil {
		t.Errorf("正文解不开: %v", err)
	}
	return string(body)
}

// Letters 到现在收下的全部。
func (s *Server) Letters() []Letter {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Letter(nil), s.letters...)
}

// Next 等下一封（从上次 Next 之后算），最多等 10 秒。
func (s *Server) Next() Letter {
	s.t.Helper()
	select {
	case <-s.arrived:
	case <-time.After(10 * time.Second):
		s.t.Fatal("等了 10 秒，信没有来")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.read++
	return s.letters[s.read-1]
}

// NoMore 过了 wait 也没有新的信。
func (s *Server) NoMore(wait time.Duration) {
	s.t.Helper()
	select {
	case <-s.arrived:
		s.t.Errorf("不该有信，却来了一封：%s", s.Letters()[len(s.Letters())-1].Subject)
	case <-time.After(wait):
	}
}
