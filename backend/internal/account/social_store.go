package account

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/userid"
)

// socialStore 是交给身份内核第三方登录入口的账号存储：账号行 + 上游身份行，只看得见第三方账号。
//
// 规则（不按邮箱认亲、一个上游身份一个账号、并发首登复用先建好的、每次登录刷新资料）都在内核里，这里只管存取。
type socialStore struct{ db *sqlx.DB }

// NewSocialStore 构造第三方账号的存储。
func NewSocialStore(db *sqlx.DB) kernel.Store { return &socialStore{db: db} }

// GetIdentity 按（上游，上游编号）找身份行；没有返回 nil 与 nil（内核的约定），查失败返回错误，两者不能混 ——
// 混了的话，数据库抖一下，老用户就被当成新人。
//
// 上游编号按字节比较：两列的排序规则都是 utf8mb4_bin。邮箱用账号上存的那一份，身份行自己不另存。
// ⭐ 账号行没了也照样交回身份行（LEFT JOIN）：那是数据坏了，由内核报错，⛔ 不当成新人去建第二个号。
func (s *socialStore) GetIdentity(ctx context.Context, provider, subject string) (*kernel.FederatedIdentity, error) {
	var row struct {
		Provider  string         `db:"provider"`
		Subject   string         `db:"subject"`
		UserID    []byte         `db:"user_id"`
		Email     sql.NullString `db:"upstream_email"`
		CreatedAt time.Time      `db:"created_at"`
	}
	err := s.db.GetContext(ctx, &row, `
		SELECT i.provider, i.subject, i.user_id, i.created_at, u.upstream_email
		  FROM upstream_identities i LEFT JOIN users u ON u.id = i.user_id
		 WHERE i.provider = ? AND i.subject = ?`, provider, subject)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("按上游身份找账号: %w", withoutValues(err))
	}
	id, err := userid.Decode(row.UserID)
	if err != nil {
		return nil, fmt.Errorf("上游身份指向的账号: %w", err)
	}
	return &kernel.FederatedIdentity{
		UserID: kernel.UserID(id), Provider: row.Provider, Subject: row.Subject,
		Email: row.Email.String, CreatedAt: row.CreatedAt,
	}, nil
}

// GetUserByID 取第三方账号；没有（包括编号属于别的种类、编号不像自己发的）返回 nil 与 nil。
func (s *socialStore) GetUserByID(ctx context.Context, id kernel.UserID) (*kernel.User, error) {
	var row struct {
		InternalID    sql.NullString `db:"internal_id"`
		Username      string         `db:"username"`
		Email         sql.NullString `db:"upstream_email"`
		EmailVerified bool           `db:"upstream_email_verified"`
		Name          sql.NullString `db:"display_name"`
		AvatarURL     sql.NullString `db:"avatar_url"`
		Status        int            `db:"status"`
		DeletedAt     sql.NullTime   `db:"deleted_at"`
	}
	err := s.db.GetContext(ctx, &row, `
		SELECT internal_id, username, upstream_email, upstream_email_verified, display_name, avatar_url, status, deleted_at
		  FROM users WHERE id = ? AND kind = ?`, storedID(id), KindThirdParty)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读第三方账号: %w", withoutValues(err))
	}
	return &kernel.User{
		ID: id, InternalID: row.InternalID.String, Username: row.Username,
		Email: row.Email.String, EmailVerified: row.EmailVerified,
		Name: row.Name.String, AvatarURL: row.AvatarURL.String,
		Enabled: (&Account{Status: row.Status}).CanLogin() && !row.DeletedAt.Valid,
	}, nil
}

// ExistsUsername 用户名有没有人用：所有种类都算，软删的也算 —— 唯一约束不看种类也不看软删，
// 漏查的话，起出来的名字每次都撞，这个人永远登不进来。
func (s *socialStore) ExistsUsername(ctx context.Context, username string) (bool, error) {
	return usernameTaken(ctx, s.db, username)
}

// CreateUserWithIdentity 一个事务里建账号行与身份行，成功后写回编号。
//
// 撞稳定键返回 kernel.ErrInternalIDTaken，撞身份或用户名是别的错误：内核对两种的处理不同（改用随机的稳定键重建 /
// 复用已经建好的账号）。撞的是哪个约束靠重查，不解析数据库的错误文字。
func (s *socialStore) CreateUserWithIdentity(ctx context.Context, u *kernel.User, fi *kernel.FederatedIdentity) error {
	id, err := userid.New()
	if err != nil {
		return fmt.Errorf("生成账号编号: %w", err)
	}
	status := StatusInactive
	if u.Enabled {
		status = StatusActive
	}
	now := time.Now().UTC()
	err = inTx(ctx, s.db, func(tx *sqlx.Tx) error {
		// ⛔ 上游的邮箱只写 upstream_email：email 是用户向本应用证明过的，找回密码认的就是它
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO users (id, username, kind, status, created_at, updated_at, internal_id,
			                   upstream_email, upstream_email_verified, display_name, avatar_url)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			userid.UserID(id), u.Username, KindThirdParty, status, now, now, nullIfEmpty(u.InternalID),
			nullIfEmpty(u.Email), u.EmailVerified, nullIfEmpty(u.Name), nullIfEmpty(u.AvatarURL)); err != nil {
			return fmt.Errorf("建账号行: %w", withoutValues(err))
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO upstream_identities (provider, subject, user_id, created_at) VALUES (?, ?, ?, ?)`,
			fi.Provider, fi.Subject, userid.UserID(id), now); err != nil {
			return fmt.Errorf("建身份行: %w", withoutValues(err))
		}
		return nil
	})
	if errors.Is(err, errUniqueConflict) && s.internalIDTaken(ctx, u.InternalID) {
		return fmt.Errorf("%w: %w", kernel.ErrInternalIDTaken, err)
	}
	if err != nil {
		return fmt.Errorf("建第三方账号: %w", err)
	}
	u.ID = kernel.UserID(id)
	fi.UserID, fi.CreatedAt = u.ID, now
	return nil
}

// internalIDTaken 稳定键是不是已经有人用了。查不了时按没有算：内核接着重查上游身份，查不到就如实报这次建号失败。
func (s *socialStore) internalIDTaken(ctx context.Context, internalID string) bool {
	if internalID == "" {
		return false
	}
	var n int
	err := s.db.GetContext(ctx, &n, `SELECT COUNT(*) FROM users WHERE internal_id = ?`, internalID)
	return err == nil && n > 0
}

// UpdateProfile 用上游这次给的资料覆盖名字、头像与上游邮箱；用户名、状态与 email 不动。
func (s *socialStore) UpdateProfile(ctx context.Context, id kernel.UserID, p kernel.Profile) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE users SET upstream_email = ?, upstream_email_verified = ?, display_name = ?, avatar_url = ?
		 WHERE id = ? AND kind = ?`,
		nullIfEmpty(p.Email), p.EmailVerified, nullIfEmpty(p.Name), nullIfEmpty(p.AvatarURL), storedID(id), KindThirdParty)
	if err != nil {
		return fmt.Errorf("刷新第三方账号的资料: %w", withoutValues(err))
	}
	return nil
}

// storedID 编号在库里的样子。
//
// 编号是空串或不像自己发的，按全零编号照样查一次：不报错（那会把「没有这个人」变成「服务出错」），
// 也不跳过查询（库不可用时要如实报错）。
func storedID(id kernel.UserID) []byte {
	stored, err := userid.Encode(string(id))
	if err != nil {
		return make([]byte, 16)
	}
	return stored
}

// errUniqueConflict 撞上唯一约束。
var errUniqueConflict = errors.New("撞上唯一约束")

const mysqlDuplicateEntry = 1062

// withoutValues 去掉数据库错误里的原文，只留错误号：原文常带着撞上的那个值（上游编号、稳定键），
// 而错误会一路进日志。连接断开、取消这些不是数据库报的错，原样保留。
func withoutValues(err error) error {
	var reported *mysql.MySQLError
	switch {
	case !errors.As(err, &reported):
		return err
	case reported.Number == mysqlDuplicateEntry:
		return errUniqueConflict
	default:
		return fmt.Errorf("数据库错误 %d", reported.Number)
	}
}

// nullIfEmpty 空串存 NULL，其余一字不改（nullStr 会把只有空白的也当成没有）。
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
