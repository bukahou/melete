// Package maillog 寄信的记录：每往发信服务器交一封记一行（时间、哪种信、成没成、没成的大类），给管理员看发信好不好。
//
// 信在回答之后才寄，没寄出去时请求的人看不出来，只有日志与这里看得到。⛔ 不记收件地址与信的内容。
package maillog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/mailer"
	"github.com/bukahou/melete/backend/internal/userid"
)

const (
	// retention 一行最多留多久；maxRows 最多留多少行，超过的从旧的开始删
	retention = 30 * 24 * time.Hour
	maxRows   = 10_000
	// purgeBatch 清理时每条语句最多删多少行：一次删太多会撑大事务
	purgeBatch = 1000

	// ReportWindow 报告里的数看近几天
	ReportWindow = 7 * 24 * time.Hour
	// recentFailures 没寄出去的列最近几封
	recentFailures = 5
)

// Store 寄信的记录。
type Store struct {
	db  *sqlx.DB
	now func() time.Time
}

// NewStore 构造。
func NewStore(db *sqlx.DB) *Store { return &Store{db: db, now: time.Now} }

var _ mailer.DeliveryLog = (*Store)(nil)

// Record 记一封。
func (s *Store) Record(ctx context.Context, d mailer.Delivery) error {
	id, err := userid.New()
	if err != nil {
		return fmt.Errorf("生成寄信记录的编号: %w", err)
	}
	var failure any
	if d.Failure != "" {
		failure = string(d.Failure)
	}
	// 往下取整到秒：列只存到秒，交给数据库会四舍五入到将来
	if _, err := s.db.ExecContext(ctx, `INSERT INTO mail_deliveries (id, sent_at, letter, locale, failure) VALUES (?, ?, ?, ?, ?)`,
		userid.UserID(id), s.now().UTC().Truncate(time.Second), d.Letter.String(), d.Locale, failure); err != nil {
		return fmt.Errorf("记寄信: %w", err)
	}
	return nil
}

// Report 近 ReportWindow 寄出几封、没寄出几封。
type Report struct {
	Sent, Failed int
	// LastSentAt 最近寄出去的一封，不限 ReportWindow；零值 = 保留着的记录里没有
	LastSentAt time.Time
	// RecentFailures 新的在前
	RecentFailures []Undelivered
}

// Undelivered 一封没寄出去的信。
type Undelivered struct {
	At     time.Time `db:"sent_at"`
	Letter string    `db:"letter"`
	Cause  string    `db:"failure"`
}

// Report 见 Report。
func (s *Store) Report(ctx context.Context) (Report, error) {
	since := s.now().UTC().Add(-ReportWindow)
	var counted struct {
		Total  int `db:"total"`
		Failed int `db:"failed"`
	}
	if err := s.db.GetContext(ctx, &counted, `SELECT COUNT(*) AS total, COUNT(failure) AS failed FROM mail_deliveries WHERE sent_at >= ?`, since); err != nil {
		return Report{}, fmt.Errorf("数寄信记录: %w", err)
	}
	out := Report{Sent: counted.Total - counted.Failed, Failed: counted.Failed}
	err := s.db.GetContext(ctx, &out.LastSentAt, `SELECT sent_at FROM mail_deliveries WHERE failure IS NULL ORDER BY sent_at DESC LIMIT 1`)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Report{}, fmt.Errorf("读最近寄出去的一封: %w", err)
	}
	if err := s.db.SelectContext(ctx, &out.RecentFailures, `SELECT sent_at, letter, failure FROM mail_deliveries
		WHERE failure IS NOT NULL AND sent_at >= ? ORDER BY sent_at DESC, id DESC LIMIT ?`, since, recentFailures); err != nil {
		return Report{}, fmt.Errorf("读没寄出去的信: %w", err)
	}
	return out, nil
}

// PurgeExpired 删掉太旧的与超过 maxRows 的，返回删了几行。
func (s *Store) PurgeExpired(ctx context.Context) (int, error) {
	before := s.now().UTC().Add(-retention)
	var oldestKept time.Time
	err := s.db.GetContext(ctx, &oldestKept, `SELECT sent_at FROM mail_deliveries ORDER BY sent_at DESC LIMIT 1 OFFSET ?`, maxRows-1)
	switch {
	case errors.Is(err, sql.ErrNoRows): // 还没到 maxRows
	case err != nil:
		return 0, fmt.Errorf("找寄信记录留到哪一行: %w", err)
	case oldestKept.After(before):
		before = oldestKept
	}
	total := 0
	for {
		res, err := s.db.ExecContext(ctx, `DELETE FROM mail_deliveries WHERE sent_at < ? LIMIT ?`, before, purgeBatch)
		if err != nil {
			return total, fmt.Errorf("清理寄信记录: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("清理寄信记录: %w", err)
		}
		total += int(n)
		if n < purgeBatch {
			return total, nil
		}
	}
}
