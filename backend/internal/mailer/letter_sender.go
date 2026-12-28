package mailer

import (
	"context"
	"errors"
	"log/slog"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/melete/backend/internal/letters"
)

var _ localaccount.MessageSender = (*LetterSender)(nil)

// LetterSender 交给身份内核的发信：换上本站的文字与版式，投递，每封留一条日志（哪种信、成没成、没成的大类）。
type LetterSender struct {
	composer *letters.Composer
	next     localaccount.MessageSender
	log      *slog.Logger
}

// NewLetterSender 构造，不连发信服务器。siteURL 是网站的地址，信里的按钮指向它。
func NewLetterSender(cfg SMTPConfig, siteURL string, log *slog.Logger) *LetterSender {
	return &LetterSender{composer: letters.NewComposer(siteURL), next: smtpSender{cfg}, log: log}
}

// SendMessage 实现 localaccount.MessageSender。
//
// 换不上本站的样子时照样寄内核自带的文字：收不到码比样子不好看严重得多。
func (s *LetterSender) SendMessage(ctx context.Context, m messages.Message) error {
	m = letters.Actual(ctx, m)
	about := []any{"letter", letters.KindOf(m).String(), "locale", m.Locale}
	if composed, err := s.composer.Compose(m); err != nil {
		s.log.WarnContext(ctx, "信没换上本站的版式，用身份内核自带的文字寄", append(about, "event", "mail.compose_failed", "err", err)...)
	} else {
		m = composed
	}
	err := s.next.SendMessage(ctx, m)
	if err == nil {
		s.log.InfoContext(ctx, "信寄出去了", append(about, "event", "mail.sent")...)
		return nil
	}
	level := slog.LevelWarn
	var failed *DeliveryError
	if errors.As(err, &failed) {
		about = append(about, "cause", string(failed.Cause), "smtp_code", failed.Code)
		if failed.Cause.needsOperator() {
			level = slog.LevelError
		}
	}
	s.log.Log(ctx, level, "信没寄出去", append(about, "event", "mail.failed", "err", err)...)
	return err
}
