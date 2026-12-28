package mailer

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/bukahou/akasha/pkg/idp/localaccount/messages"

	"github.com/bukahou/melete/backend/internal/letters"
)

var _ localaccount.MessageSender = (*LetterSender)(nil)

// Delivery 一封信寄得怎么样。⛔ 没有收件地址。
type Delivery struct {
	Letter letters.Kind
	Locale string
	// Failure 没寄出去的原因大类；空 = 发信服务器收下了
	Failure Cause
}

// DeliveryLog 寄信的记录存在哪（maillog.Store 满足）。
type DeliveryLog interface {
	Record(ctx context.Context, d Delivery) error
}

// LetterSender 交给身份内核的发信：换上本站的文字与版式，投递，每封留一条日志、记一行（哪种信、成没成、没成的大类）。
//
// 走到投递这一步的才记得到：被限量的、同时在寄的太多而没轮到的，只有身份内核的事件。
type LetterSender struct {
	composer   *letters.Composer
	next       localaccount.MessageSender
	deliveries DeliveryLog
	log        *slog.Logger
}

// NewLetterSender 构造，不连发信服务器。siteURL 是网站的地址，信里的按钮指向它。
func NewLetterSender(cfg SMTPConfig, siteURL string, deliveries DeliveryLog, log *slog.Logger) *LetterSender {
	return &LetterSender{composer: letters.NewComposer(siteURL), next: smtpSender{cfg}, deliveries: deliveries, log: log}
}

// recordTimeout 记一行最多等多久。
const recordTimeout = 3 * time.Second

// record 记不进去只留一条日志，⛔ 不影响寄信。不随投递的 ctx 取消：投递超时的话它已经到期了，而那一次正是要记的。
func (s *LetterSender) record(ctx context.Context, d Delivery) {
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	if err := s.deliveries.Record(recordCtx, d); err != nil {
		s.log.WarnContext(ctx, "这封信寄得怎么样没记下来，管理页上会少一封", "event", "mail.record_failed", "letter", d.Letter.String(), "err", err)
	}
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
		s.record(ctx, Delivery{Letter: letters.KindOf(m), Locale: m.Locale})
		s.log.InfoContext(ctx, "信寄出去了", append(about, "event", "mail.sent")...)
		return nil
	}
	level, cause := slog.LevelWarn, CauseOther
	var failed *DeliveryError
	if errors.As(err, &failed) {
		cause = failed.Cause
		about = append(about, "cause", string(failed.Cause), "smtp_code", failed.Code)
		if failed.Cause.needsOperator() {
			level = slog.LevelError
		}
	}
	s.record(ctx, Delivery{Letter: letters.KindOf(m), Locale: m.Locale, Failure: cause})
	s.log.Log(ctx, level, "信没寄出去", append(about, "event", "mail.failed", "err", err)...)
	return err
}
