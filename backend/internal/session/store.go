// Package session 是登录会话：一台设备登录一次一条，续期令牌每次续期都换。两种账号（用户名 + 密码、第三方）同一套。
//
// 存储里只有续期令牌的哈希，明文只在建会话与续期的返回值里出现一次。
package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/userid"
)

// Lifetime 续期令牌的有效期，每次续期从头算。
const Lifetime = 30 * 24 * time.Hour

// Origin 一条会话是怎么认证来的。续期不改它。
type Origin struct {
	// AuthenticatedAt 核对身份的时刻；零值 = 不知道（加这一列之前建的会话）
	AuthenticatedAt time.Time
	// Upstream 经哪个上游登录；空 = 用户名 + 密码
	Upstream string
}

// Session 一条会话。⛔ 不带令牌，也不带哈希。
type Session struct {
	ID     string
	UserID string
	Origin
	CreatedAt    time.Time
	LastActiveAt time.Time
	ExpiresAt    time.Time
	// DeviceInfo、ClientIP 给本人辨认「这是不是我」。ClientIP 是解析好的可信地址（clientsource），空 = 不知道
	DeviceInfo string
	ClientIP   string
}

// RenewOutcome 一次续期的结果。三种没换成的，处置不同，⛔ 不能混成一个「失败」。
type RenewOutcome int

const (
	// RenewUnknown 查不出这张令牌的来历：只拒绝这一次。放在零值：漏赋值时不会误踢所有设备
	RenewUnknown RenewOutcome = iota
	// Renewed 换好了
	Renewed
	// RenewReplayed 一条还有效的会话，已经换下的那张令牌又来了：有两方拿着同一条会话，要踢掉这个人的全部会话
	RenewReplayed
	// RenewEnded 会话已经结束（登出、被踢、过期）：正常情况，只拒绝这一次。⛔ 不当成重放：
	// 没有第二方要踢，而被踢的设备例行续期就会走到这里，踢全部等于把本人也踢了
	RenewEnded
)

// Store 会话表。它也是身份内核踢会话的那只手（localaccount.SessionRevoker），所以 ctx 可能比请求活得久。
type Store struct {
	db  *sqlx.DB
	now func() time.Time
}

// NewStore 构造。
func NewStore(db *sqlx.DB) *Store { return &Store{db: db, now: time.Now} }

var _ localaccount.SessionRevoker = (*Store)(nil)

// Create 建一条会话，返回续期令牌（只出现这一次）与建好的会话。
func (s *Store) Create(ctx context.Context, userID string, origin Origin, deviceInfo, clientIP string) (string, Session, error) {
	id, err := userid.New()
	if err != nil {
		return "", Session{}, fmt.Errorf("生成会话编号: %w", err)
	}
	// ⚠️ 往下取整到秒：列只存到秒，交给数据库会四舍五入，建立时刻可能比真的晚，登出所有人时就漏掉它
	now := s.now().UTC().Truncate(time.Second)
	created := Session{
		ID: id, UserID: userID, Origin: origin, CreatedAt: now, LastActiveAt: now, ExpiresAt: now.Add(Lifetime),
		DeviceInfo: deviceInfo, ClientIP: clientIP,
	}
	token := newRefreshToken()
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO user_sessions (id, user_id, refresh_hash, device_info, client_ip, created_at, last_active_at, expires_at,
		                           authenticated_at, upstream)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userid.UserID(id), userid.UserID(userID), hashRefreshToken(token), nullIfEmpty(deviceInfo), nullIfEmpty(clientIP),
		now, now, created.ExpiresAt, nullIfZero(origin.AuthenticatedAt), nullIfEmpty(origin.Upstream))
	if err != nil {
		return "", Session{}, fmt.Errorf("建会话: %w", err)
	}
	return token, created, nil
}

// Renew 用一张续期令牌换下一张。除了 RenewUnknown，都带着会话是谁的。
//
// ⛔ 换令牌是一条按旧哈希匹配的 UPDATE，按影响行数判：先查再改的话，同时来的两个请求各换出一张，一条会话分成两条。
func (s *Store) Renew(ctx context.Context, token string) (next string, renewed Session, outcome RenewOutcome, err error) {
	next = newRefreshToken()
	oldHash, newHash := hashRefreshToken(token), hashRefreshToken(next)
	err = s.inTx(ctx, func(tx *sqlx.Tx) error {
		outcome, renewed = RenewUnknown, Session{} // 撞上别的事务时整个重来
		now := s.now().UTC()
		res, err := tx.ExecContext(ctx, `
			UPDATE user_sessions SET prev_refresh_hash = ?, refresh_hash = ?, expires_at = ?, last_active_at = ?
			 WHERE refresh_hash = ? AND revoked_at IS NULL AND expires_at > ?`,
			oldHash, newHash, now.Add(Lifetime), now, oldHash, now)
		if err != nil {
			return fmt.Errorf("换续期令牌: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return fmt.Errorf("换续期令牌: %w", err)
		} else if n == 1 {
			outcome = Renewed
			_, renewed, _, err = findByHash(ctx, tx, "refresh_hash", newHash, now)
			return err
		}
		// 没换成：是现在这张、但会话已经结束；还是已经换下的那张；还是不认识
		found, current, _, err := findByHash(ctx, tx, "refresh_hash", oldHash, now)
		if err != nil {
			return err
		}
		if found {
			outcome, renewed = RenewEnded, current
			return nil
		}
		found, previous, live, err := findByHash(ctx, tx, "prev_refresh_hash", oldHash, now)
		if err != nil || !found {
			return err
		}
		outcome, renewed = RenewEnded, previous
		if live {
			outcome = RenewReplayed
		}
		return nil
	})
	if err != nil {
		return "", Session{}, RenewUnknown, err
	}
	return next, renewed, outcome, nil
}

// findByHash 按一列哈希找会话；live = 没被吊销、没过期。
func findByHash(ctx context.Context, tx *sqlx.Tx, column string, hash []byte, now time.Time) (found bool, out Session, live bool, err error) {
	var row struct {
		sessionRow
		RevokedAt sql.NullTime `db:"revoked_at"`
	}
	err = tx.GetContext(ctx, &row, `SELECT `+sessionColumns+`, revoked_at FROM user_sessions WHERE `+column+` = ?`, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, Session{}, false, nil
	}
	if err != nil {
		return false, Session{}, false, fmt.Errorf("按令牌找会话: %w", err)
	}
	out, err = row.session()
	return err == nil, out, !row.RevokedAt.Valid && out.ExpiresAt.After(now), err
}

// IsUsable 这条会话此刻还算不算数：没结束、没过期，而且人还能登录。每个请求都问它，所以只走两个主键。
func (s *Store) IsUsable(ctx context.Context, userID, sessionID string) (bool, error) {
	var n int
	err := s.db.GetContext(ctx, &n, `
		SELECT COUNT(*) FROM user_sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.id = ? AND s.user_id = ? AND s.revoked_at IS NULL AND s.expires_at > ?
		   AND u.status = ? AND u.deleted_at IS NULL`,
		userid.UserID(sessionID), userid.UserID(userID), s.now().UTC(), account.StatusActive)
	if err != nil {
		return false, fmt.Errorf("核对会话: %w", err)
	}
	return n == 1, nil
}

// List 一个人现在有效的会话，最近用过的在前。
func (s *Store) List(ctx context.Context, userID string) ([]Session, error) {
	var rows []sessionRow
	if err := s.db.SelectContext(ctx, &rows, `SELECT `+sessionColumns+` FROM user_sessions
		WHERE user_id = ? AND revoked_at IS NULL AND expires_at > ? ORDER BY last_active_at DESC`,
		userid.UserID(userID), s.now().UTC()); err != nil {
		return nil, fmt.Errorf("列会话: %w", err)
	}
	out := make([]Session, 0, len(rows))
	for _, row := range rows {
		one, err := row.session()
		if err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	return out, nil
}

// ============ 结束会话 ============

// EndByToken 登出：结束这张续期令牌的会话。没有这条会话也算成功。
func (s *Store) EndByToken(ctx context.Context, token string) error {
	_, err := s.end(ctx, "refresh_hash = ?", hashRefreshToken(token))
	return err
}

// End 登出一台。⛔ 必须同时对得上是谁的：只按会话编号的话，知道别人的编号就能把别人登出。
func (s *Store) End(ctx context.Context, userID, sessionID string) error {
	_, err := s.end(ctx, "id = ? AND user_id = ?", userid.UserID(sessionID), userid.UserID(userID))
	return err
}

// RevokeUserSessions 踢掉一个人的全部会话，返回几条。
func (s *Store) RevokeUserSessions(ctx context.Context, userID kernel.UserID) (int, error) {
	return s.end(ctx, "user_id = ?", userid.UserID(userID))
}

// RevokeOtherSessions 踢掉一个人除 keepSessionID 之外的全部会话，返回几条。
func (s *Store) RevokeOtherSessions(ctx context.Context, userID kernel.UserID, keepSessionID string) (int, error) {
	return s.end(ctx, "user_id = ? AND id <> ?", userid.UserID(userID), userid.UserID(keepSessionID))
}

// revokeBatch 登出所有人时每条语句最多改多少行：一次改太多会撑大事务。
const revokeBatch = 1000

// RevokeSessionsCreatedBefore 踢掉所有人的、建立得早于 before 的会话。分批做，每批各自提交；
// 中途出错返回已经踢掉的条数，再调一次接着做。
func (s *Store) RevokeSessionsCreatedBefore(ctx context.Context, before time.Time) (int, error) {
	total := 0
	for {
		n, err := s.end(ctx, "created_at < ? LIMIT ?", before.UTC(), revokeBatch)
		total += n
		if err != nil || n < revokeBatch {
			return total, err
		}
	}
}

// end 结束符合条件的会话，返回几条。
//
// ⭐ 撞上别的事务要重来：一个人的几台设备正在续期（各改一行）时踢掉他的全部会话（一条语句改好几行），锁的次序对不上就是死锁，
// 数据库挑一个报错。挑中的是这一条而不重来的话，身份内核到此为止、不再推吊销纪元 —— 停用之后，手里的令牌还能用到过期。
func (s *Store) end(ctx context.Context, condition string, args ...any) (int, error) {
	n, err := retryOnConflict(func() (int64, error) {
		res, err := s.db.ExecContext(ctx, `UPDATE user_sessions SET revoked_at = ? WHERE revoked_at IS NULL AND `+condition,
			append([]any{s.now().UTC()}, args...)...)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	})
	if err != nil {
		return 0, fmt.Errorf("结束会话: %w", err)
	}
	return int(n), nil
}

// ============ 数据库 ============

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
