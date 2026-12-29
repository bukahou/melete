package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/userid"
)

// 会话表的行、事务，与撞上别的事务时怎么重来。

const sessionColumns = `id, user_id, created_at, last_active_at, expires_at, device_info, client_ip, authenticated_at, upstream`

type sessionRow struct {
	ID              []byte         `db:"id"`
	UserID          []byte         `db:"user_id"`
	CreatedAt       time.Time      `db:"created_at"`
	LastActiveAt    time.Time      `db:"last_active_at"`
	ExpiresAt       time.Time      `db:"expires_at"`
	DeviceInfo      sql.NullString `db:"device_info"`
	ClientIP        sql.NullString `db:"client_ip"`
	AuthenticatedAt sql.NullTime   `db:"authenticated_at"`
	Upstream        sql.NullString `db:"upstream"`
}

func (r sessionRow) session() (Session, error) {
	id, err := userid.Decode(r.ID)
	if err != nil {
		return Session{}, fmt.Errorf("会话编号: %w", err)
	}
	userID, err := userid.Decode(r.UserID)
	if err != nil {
		return Session{}, fmt.Errorf("会话的账号编号: %w", err)
	}
	return Session{
		ID: id, UserID: userID, Origin: Origin{AuthenticatedAt: r.AuthenticatedAt.Time, Upstream: r.Upstream.String},
		CreatedAt: r.CreatedAt, LastActiveAt: r.LastActiveAt, ExpiresAt: r.ExpiresAt,
		DeviceInfo: r.DeviceInfo.String, ClientIP: r.ClientIP.String,
	}, nil
}

// heldSession 按令牌找到的一条会话，连同判断要用、⛔ 不出本包的两样。
type heldSession struct {
	Session
	refreshHash []byte
	revoked     bool
}

// liveAt 没被吊销、没过期。
func (h heldSession) liveAt(now time.Time) bool { return !h.revoked && h.ExpiresAt.After(now) }

// 会话行里的两列哈希：现在的那张，与刚换下的那张。
const (
	currentHash  = "refresh_hash"
	replacedHash = "prev_refresh_hash"
)

// findByHash 按一列哈希找会话，结束了的也找得到。
func findByHash(ctx context.Context, tx *sqlx.Tx, column string, hash []byte) (out heldSession, found bool, err error) {
	var row struct {
		sessionRow
		RefreshHash []byte       `db:"refresh_hash"`
		RevokedAt   sql.NullTime `db:"revoked_at"`
	}
	err = tx.GetContext(ctx, &row, `SELECT `+sessionColumns+`, refresh_hash, revoked_at FROM user_sessions WHERE `+column+` = ?`, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return heldSession{}, false, nil
	}
	if err != nil {
		return heldSession{}, false, fmt.Errorf("按令牌找会话: %w", err)
	}
	one, err := row.session()
	return heldSession{Session: one, refreshHash: row.RefreshHash, revoked: row.RevokedAt.Valid}, err == nil, err
}

// inTx 一个读已提交的事务：没换成令牌时要读到别的请求刚提交的结果，可重复读只看得到事务开始时的样子。
func (s *Store) inTx(ctx context.Context, f func(tx *sqlx.Tx) error) error {
	_, err := retryOnConflict(func() (struct{}, error) {
		tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return struct{}{}, fmt.Errorf("开启事务: %w", err)
		}
		defer func() { _ = tx.Rollback() }() // 提交之后再回滚是空操作
		if err := f(tx); err != nil {
			return struct{}{}, err
		}
		if err := tx.Commit(); err != nil {
			return struct{}{}, fmt.Errorf("提交事务: %w", err)
		}
		return struct{}{}, nil
	})
	return err
}

const conflictAttempts = 3

// transactionConflicts 与另一个事务撞上、本事务已经整个回滚的错误号：从头再来一次就行。
var transactionConflicts = []uint16{
	1213, // 死锁
	9007, // TiDB：写冲突
	8002, // TiDB：SELECT FOR UPDATE 的写冲突
}

func isTransactionConflict(err error) bool {
	var reported *mysql.MySQLError
	return errors.As(err, &reported) && slices.Contains(transactionConflicts, reported.Number)
}

// retryOnConflict 撞上别的事务时再来，一共 conflictAttempts 次。
func retryOnConflict[T any](do func() (T, error)) (out T, err error) {
	for range conflictAttempts {
		if out, err = do(); !isTransactionConflict(err) {
			break
		}
	}
	return out, err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullIfZero 零值存 NULL；往下取整到秒，免得数据库四舍五入成「认证在将来」。
func nullIfZero(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Truncate(time.Second)
}
