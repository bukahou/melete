package account

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/userid"
)

var ErrNotFound = errors.New("account not found")

// FederatedProfile 是上游（Akasha）登录带回来的资料。
//
// ⚠️ Email 是【上游的说法】：只写进 users.upstream_email，只用于在管理页上辨认人，
// ⛔ 绝不写进 users.email、⛔ 绝不用于找回密码 / 认证 / 按邮箱认亲 —— 那等于把安全责任委托给上游。
// （与 geass 同一条纪律；2026-10-08 发现 melete 一直只存了显示名，邮箱与头像拿到了却被丢掉）
type FederatedProfile struct {
	Subject   string
	Display   string
	Email     string
	AvatarURL string
}

// Repository 是账号数据的读写契约。
type Repository interface {
	FindByID(ctx context.Context, id string) (*Account, error)
	// EstablishFederated 幂等确立联邦账号：按 (provider, subject) 找，找不到则建（建号时写入上游资料）。
	EstablishFederated(ctx context.Context, provider string, p FederatedProfile) (*Account, error)
	// UpstreamOf 第三方账号经哪个上游登录，如 "google"、"akasha"；没有上游身份的是空串。
	UpstreamOf(ctx context.Context, id string) (string, error)
	// TouchLogin 记一次成功登录（users.last_login_at）。
	TouchLogin(ctx context.Context, id string) error
}

type mysqlRepository struct{ db *sqlx.DB }

func NewMySQLRepository(db *sqlx.DB) Repository { return &mysqlRepository{db: db} }

// userRow 是 users 表到 Account 的搬运层。
// ⚠️ id 在库里是 BINARY(16)，进 Go 才变成 canonical 文本。
type userRow struct {
	ID           []byte         `db:"id"`
	Username     string         `db:"username"`
	PasswordHash sql.NullString `db:"password_hash"`
	ChangedAt    sql.NullTime   `db:"password_changed_at"`
	DisplayName  sql.NullString `db:"display_name"`
	Status       int            `db:"status"`
}

func (r userRow) toAccount() (*Account, error) {
	id, err := userid.Decode(r.ID)
	if err != nil {
		return nil, fmt.Errorf("账号 id: %w", err)
	}
	a := &Account{ID: id, Username: r.Username, Status: r.Status, PasswordChangedAt: r.ChangedAt.Time}
	if r.PasswordHash.Valid {
		a.PasswordHash = &r.PasswordHash.String
	}
	if r.DisplayName.Valid {
		a.Display = &r.DisplayName.String
	}
	return a, nil
}

const userCols = `id, username, password_hash, password_changed_at, display_name, status`

func (r *mysqlRepository) FindByID(ctx context.Context, id string) (*Account, error) {
	bin, err := userid.Encode(id)
	if err != nil {
		// ⚠️ id 形态不对不是「没找到」——它说明调用方拿到的 id 来路不明
		// （伪造的 token、旧格式的 sub）。⛔ 不静默成 ErrNotFound。
		return nil, fmt.Errorf("查询账号: %w", err)
	}
	var row userRow
	err = r.db.GetContext(ctx, &row,
		`SELECT `+userCols+` FROM users WHERE id = ? AND deleted_at IS NULL`, bin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询账号 %s: %w", id, err)
	}
	return row.toAccount()
}

// EstablishFederated 按 (provider, subject) 找账号，找不到就建。
//
// ⛔ 找不到时【直接建新账号】，⛔ 不去按邮箱找已有账号 ——
// 自动按邮箱认亲等于把安全责任委托给上游（形状照 geass-v3 的
// LoginWithIdentity，案卷裁决 ①(b) 指定）。
//
// ⚠️ 建 users 与建 identities 必须同一事务：两步同生共死，⛔ 不留孤儿 user 行。
func (r *mysqlRepository) EstablishFederated(ctx context.Context, provider string, p FederatedProfile) (*Account, error) {
	subject, display := p.Subject, p.Display
	if a, err := r.findByIdentity(ctx, provider, subject); err == nil {
		// ⭐ 老账号：每次登录都用上游的最新资料覆盖（2026-10-09 用户裁定 a）——
		//   Melete 里没有任何编辑资料的入口，上游就是唯一来源；不同步的话，
		//   建号时没存下邮箱 / 头像的老账号会永远是空的。
		if err := r.syncProfile(ctx, a.ID, p); err != nil {
			return nil, err
		}
		if display != "" {
			a.Display = &display
		}
		return a, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	if strings.TrimSpace(display) == "" {
		display = "学习者" // 上游没给任何名字时的兜底 —— 只在建号时用，⛔ 不参与同步
	}
	username, err := GenerateFederatedUsername(provider, display, func(name string) (bool, error) {
		return usernameTaken(ctx, r.db, name)
	})
	if err != nil {
		return nil, err
	}
	id, err := userid.New()
	if err != nil {
		return nil, fmt.Errorf("生成账号 id: %w", err)
	}
	bin, err := userid.Encode(id)
	if err != nil {
		return nil, err
	}

	err = inTx(ctx, r.db, func(tx *sqlx.Tx) error {
		now := time.Now().UTC()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO users (id, username, kind, status, created_at, updated_at, display_name, upstream_email, avatar_url)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			bin, username, KindThirdParty, StatusActive, now, now, nullStr(display), nullStr(p.Email), nullStr(p.AvatarURL)); err != nil {
			return fmt.Errorf("建立联邦账号: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO identities (provider, subject, user_id, created_at)
			VALUES (?, ?, ?, ?)`, provider, subject, bin, now); err != nil {
			return fmt.Errorf("建立身份关联: %w", err)
		}
		return nil
	})
	if err != nil {
		// ⭐ 并发首登：另一个请求抢先建好了同一个上游身份，我们这笔撞唯一索引
		// 整体回滚。正确行为是【复用它建好的那个账号】而不是把 500 抛给用户 ——
		// 两个请求本来就在为同一个人建号，谁先谁后无所谓。
		//
		// ⚠️ ⛔ 不去匹配驱动特定的错误码（那随 MySQL/TiDB 版本漂移），
		// 而是直接重查：撞唯一索引的一方会被数据库阻塞到先来者提交为止，
		// 所以拿到错误的那一刻，赢家的事务（含 identities 行）已经提交完毕，
		// 重查必然命中。（形状照 geass-v3 federated_service.go:137）
		//
		// ⚠️ melete 旧实现靠 `INSERT ... ON DUPLICATE KEY UPDATE` 天然幂等，
		// 换成两表同事务之后【那个天然性没有了】，必须显式补这一段。
		if a, qerr := r.findByIdentity(ctx, provider, subject); qerr == nil {
			return a, nil
		}
		return nil, err
	}
	return &Account{ID: id, Username: username, Display: nullPtr(display), Status: StatusActive}, nil
}

// syncProfile 用上游资料覆盖本地副本。
// ⚠️ 上游这一次没给的字段（空串）⛔ 不覆盖成空 —— 某次 scope 不全不该把已有的资料抹掉。
// ⚠️ 只写 display_name / upstream_email / avatar_url，⛔ 绝不碰 email（那是本应用验证过的地址）。
func (r *mysqlRepository) syncProfile(ctx context.Context, id string, p FederatedProfile) error {
	bin, err := userid.Encode(id)
	if err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx, `
		UPDATE users SET
		  display_name   = COALESCE(?, display_name),
		  upstream_email = COALESCE(?, upstream_email),
		  avatar_url     = COALESCE(?, avatar_url)
		WHERE id = ?`, nullStr(p.Display), nullStr(p.Email), nullStr(p.AvatarURL), bin); err != nil {
		return fmt.Errorf("同步上游资料: %w", err)
	}
	return nil
}

// TouchLogin 记一次成功登录。⚠️ 只写 last_login_at，⛔ 不动 updated_at —— 那一列属于账号资料的变更。
func (r *mysqlRepository) TouchLogin(ctx context.Context, id string) error {
	bin, err := userid.Encode(id)
	if err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, time.Now().UTC(), bin); err != nil {
		return fmt.Errorf("记录登录时间: %w", err)
	}
	return nil
}

// UpstreamOf 直连上游的与经 akasha 的，身份各记在一张表里；两张都有的（先经 akasha、后来改成直连的）算直连的那家。
// ⚠️ 要写明次序：没有 ORDER BY 时，库交回哪一行是不定的。
func (r *mysqlRepository) UpstreamOf(ctx context.Context, id string) (provider string, err error) {
	bin, err := userid.Encode(id)
	if err != nil {
		return "", err
	}
	err = r.db.GetContext(ctx, &provider, `
		SELECT provider FROM (
		  SELECT provider, 0 AS via_akasha FROM upstream_identities WHERE user_id = ?
		  UNION ALL SELECT provider, 1 FROM identities WHERE user_id = ?
		) known ORDER BY via_akasha, provider LIMIT 1`, bin, bin)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("读账号的上游: %w", err)
	}
	return provider, nil
}

func (r *mysqlRepository) findByIdentity(ctx context.Context, provider, subject string) (*Account, error) {
	var row userRow
	err := r.db.GetContext(ctx, &row, `
		SELECT u.id, u.username, u.password_hash, u.password_changed_at, u.display_name, u.status
		  FROM identities i JOIN users u ON u.id = i.user_id
		 WHERE i.provider = ? AND i.subject = ? AND u.deleted_at IS NULL`, provider, subject)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("按上游身份查账号: %w", err)
	}
	return row.toAccount()
}

func inTx(ctx context.Context, db *sqlx.DB, fn func(*sqlx.Tx) error) error {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交事务: %w", err)
	}
	return nil
}

func nullStr(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func nullPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
