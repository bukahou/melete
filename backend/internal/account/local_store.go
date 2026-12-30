package account

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	kernel "github.com/bukahou/akasha/pkg/idp/account"
	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/userid"
)

// LocalStore 是交给身份内核本地账号入口的账号存储：读账号、建账号、按登录名找人、改登录名与名字、口令。只看得见邮箱 + 密码的账号。
//
// ⛔ 不能把它交给第三方登录入口，也不能反过来：读得到第三方账号，找回与设定码就能给它设上一个口令，等于账号被接管。
// 规则（口令怎么核对、锁定、验证码、谁能改什么）都在内核里，这里只管存取。
//
// ⚠️ 收到的 ctx 可能比请求活得久（写口令、踢会话这一串不随请求取消），不能依赖请求结束就没了的东西。
type LocalStore struct{ db *sqlx.DB }

// NewLocalStore 构造本地账号的存储。
func NewLocalStore(db *sqlx.DB) *LocalStore { return &LocalStore{db: db} }

var (
	_ localaccount.UserReader            = (*LocalStore)(nil)
	_ localaccount.IdentifierStore       = (*LocalStore)(nil)
	_ localaccount.UnverifiedEmailFinder = (*LocalStore)(nil)
	_ localaccount.LocalUserCreator      = (*LocalStore)(nil)
	_ localaccount.ProfileWriter         = (*LocalStore)(nil)
	_ localaccount.PasswordStore         = (*LocalStore)(nil)
)

type localRow struct {
	ID            []byte         `db:"id"`
	Username      string         `db:"username"`
	Email         sql.NullString `db:"email"`
	EmailVerified bool           `db:"email_verified"`
	Name          sql.NullString `db:"display_name"`
	AvatarURL     sql.NullString `db:"avatar_url"`
	Status        int            `db:"status"`
	DeletedAt     sql.NullTime   `db:"deleted_at"`
	PasswordHash  sql.NullString `db:"password_hash"`
	MustChange    bool           `db:"must_change"`
	ChangedAt     sql.NullTime   `db:"password_changed_at"`
}

// find 取这个编号的本地账号。编号是空串或不像自己发的，照样查一次、当没有（见 storedID）：
// 内核按登录名找不到人时也用空编号走一遍，让请求的往返次数不随账号在不在而变。
func (s *LocalStore) find(ctx context.Context, id kernel.UserID) (row localRow, found bool, err error) {
	err = s.db.GetContext(ctx, &row, `
		SELECT id, username, email, email_verified, display_name, avatar_url, status, deleted_at,
		       password_hash, must_change, password_changed_at
		  FROM users WHERE id = ? AND kind = ?`, storedID(id), KindLocal)
	if errors.Is(err, sql.ErrNoRows) {
		return localRow{}, false, nil
	}
	if err != nil {
		return localRow{}, false, fmt.Errorf("读本地账号: %w", withoutValues(err))
	}
	return row, true, nil
}

// ============ 读账号 ============

// GetLocalUser 取本地账号；没有（包括编号属于第三方账号）返回 nil 与 nil。停用与软删都算不能用。
func (s *LocalStore) GetLocalUser(ctx context.Context, id kernel.UserID) (*kernel.User, error) {
	row, found, err := s.find(ctx, id)
	if !found || err != nil {
		return nil, err // 内核的约定：没有时是 nil 与 nil
	}
	return &kernel.User{
		ID: id, Username: row.Username, Email: row.Email.String, EmailVerified: row.EmailVerified,
		Name: row.Name.String, AvatarURL: row.AvatarURL.String,
		Enabled: (&Account{Status: row.Status}).CanLogin() && !row.DeletedAt.Valid,
	}, nil
}

// ============ 登录名 ============

// FindByIdentifier 按用户名或邮箱找本地账号。⛔ 没验证过的邮箱不拿来找人：找回会落到一个没证明过收得到这个地址的账号上。
//
// 比较规则是列的排序规则（不分大小写），所以只交回是谁，不交回存着的写法。停用的、软删的也交回：
// 能不能登录由内核在口令对了之后看，而它们的名字仍然占着唯一约束。
func (s *LocalStore) FindByIdentifier(ctx context.Context, id localaccount.Identifier) (localaccount.IdentifierOwner, bool, error) {
	var condition string
	switch id.Kind {
	case localaccount.IdentifierUsername:
		condition = "username = ?"
	case localaccount.IdentifierEmail:
		condition = "email = ? AND email_verified = 1"
	default:
		return localaccount.IdentifierOwner{}, false, fmt.Errorf("不认识的登录名种类 %q", id.Kind)
	}
	var stored []byte
	err := s.db.GetContext(ctx, &stored, `SELECT id FROM users WHERE kind = ? AND `+condition, KindLocal, id.Value)
	if errors.Is(err, sql.ErrNoRows) {
		return localaccount.IdentifierOwner{}, false, nil
	}
	if err != nil {
		return localaccount.IdentifierOwner{}, false, fmt.Errorf("按登录名找本地账号: %w", withoutValues(err))
	}
	owner, err := userid.Decode(stored)
	if err != nil {
		return localaccount.IdentifierOwner{}, false, fmt.Errorf("本地账号的编号: %w", err)
	}
	return localaccount.IdentifierOwner{UserID: kernel.UserID(owner), Verified: true}, true, nil
}

// FindUsersByUnverifiedEmail 哪些本地账号填着这个地址、还没验证过。同一个没验证的地址可以有好几个账号填着。
// 只有凭设定码设口令时用得到（邀请发到了还没验证的邮箱）；登录与找回不看它。
func (s *LocalStore) FindUsersByUnverifiedEmail(ctx context.Context, email string) ([]kernel.UserID, error) {
	var stored [][]byte
	if err := s.db.SelectContext(ctx, &stored, `SELECT id FROM users WHERE kind = ? AND email = ? AND email_verified = 0`, KindLocal, email); err != nil {
		return nil, fmt.Errorf("按没验证的邮箱找本地账号: %w", withoutValues(err))
	}
	owners := make([]kernel.UserID, 0, len(stored))
	for _, raw := range stored {
		id, err := userid.Decode(raw)
		if err != nil {
			return nil, fmt.Errorf("本地账号的编号: %w", err)
		}
		owners = append(owners, kernel.UserID(id))
	}
	return owners, nil
}

// EmailOnFile 有没有本地账号填着这个邮箱：没验证过的、停用的、软删的都算。
//
// 管理员建号之前问：两个账号填着同一个没验证的地址时，谁也凭不了寄到那里的设定码设密码（分不出是给哪一个的）。
func (s *LocalStore) EmailOnFile(ctx context.Context, email string) (bool, error) {
	var n int
	if err := s.db.GetContext(ctx, &n, `SELECT COUNT(*) FROM users WHERE kind = ? AND email = ?`, KindLocal, email); err != nil {
		return false, fmt.Errorf("查邮箱有没有账号填着: %w", withoutValues(err))
	}
	return n > 0, nil
}

// ListIdentifiers 一个本地账号的用户名与邮箱；没有这个账号时是空的，不报错。
// 用户名照样交给内核（它的约定）：登录名只认邮箱是策略定的，内核只拿它核对「新口令不能与它相同」。
func (s *LocalStore) ListIdentifiers(ctx context.Context, id kernel.UserID) ([]localaccount.IdentifierInfo, error) {
	row, found, err := s.find(ctx, id)
	if !found || err != nil {
		return nil, err
	}
	out := []localaccount.IdentifierInfo{{Kind: localaccount.IdentifierUsername, Value: row.Username, Verified: true}}
	if row.Email.String != "" {
		out = append(out, localaccount.IdentifierInfo{Kind: localaccount.IdentifierEmail, Value: row.Email.String, Verified: row.EmailVerified})
	}
	return out, nil
}

var (
	errUsernameTaken = localaccount.NewError(localaccount.CodeUsernameTaken, "用户名已被占用")
	errEmailTaken    = localaccount.NewError(localaccount.CodeEmailTaken, "邮箱已被占用")
)

// SaveIdentifier 改用户名或邮箱；邮箱与「验证过没有」在同一条语句里写。撞唯一约束时说是哪一种。
func (s *LocalStore) SaveIdentifier(ctx context.Context, id kernel.UserID, info localaccount.IdentifierInfo) error {
	var assignment string
	var values []any
	var taken error
	switch info.Kind {
	case localaccount.IdentifierUsername:
		assignment, values, taken = "username = ?", []any{info.Value}, errUsernameTaken
	case localaccount.IdentifierEmail:
		assignment, values, taken = "email = ?, email_verified = ?", []any{info.Value, info.Verified}, errEmailTaken
	default:
		return fmt.Errorf("不认识的登录名种类 %q", info.Kind)
	}
	n, err := s.update(ctx, assignment, values, id)
	if errors.Is(err, errUniqueConflict) {
		return taken // 一条语句只写了这一种登录名，撞的只能是它
	}
	if err != nil {
		return fmt.Errorf("改登录名: %w", err)
	}
	if n == 0 { // 没有这个人，或者写的值与原来完全相同
		if _, found, err := s.find(ctx, id); err != nil || !found {
			return fmt.Errorf("改登录名时账号不在了: %w", errors.Join(ErrNotFound, err))
		}
	}
	return nil
}

// ============ 建账号、改名字 ============

// createAttempts 生成的用户名与同时建的另一个账号撞上时，最多换几个再试。
const createAttempts = 5

// CreateLocalUser 建一个本地账号，还没有口令（内核接着用 SavePassword 写）。名字必须有，已经按规则核对过。
//
// users.username 在这里生成（GenerateUsername），⛔ 不用 u.Username：没有用户名这一项，策略也不让内核给。
// 唯一约束因此只有验证过的邮箱会撞得到人眼前；撞上用户名的（查完到写入之间被别人用了）换一个再来 —— 说成失败的话，
// 注册的验证码已经用掉了。
func (s *LocalStore) CreateLocalUser(ctx context.Context, u localaccount.NewLocalUser) (kernel.UserID, error) {
	if u.Name == "" {
		return "", errors.New("建本地账号没有给名字")
	}
	id, err := userid.New()
	if err != nil {
		return "", fmt.Errorf("生成账号编号: %w", err)
	}
	for range createAttempts {
		username, err := GenerateUsername(localUsernamePrefix, u.Name, func(name string) (bool, error) { return usernameTaken(ctx, s.db, name) })
		if err != nil {
			return "", err
		}
		err = s.insert(ctx, id, username, u)
		if err == nil {
			return kernel.UserID(id), nil
		}
		if !errors.Is(err, errUniqueConflict) {
			return "", fmt.Errorf("建本地账号: %w", err)
		}
		// 编号是新的、没有稳定键，撞的只会是验证过的邮箱或用户名。⛔ 不解析数据库的错误文字，重查
		taken, err := s.emailVerifiedByAnother(ctx, u)
		if err != nil {
			return "", err
		}
		if taken {
			return "", errEmailTaken
		}
	}
	return "", errors.New("建本地账号：生成的用户名一直与别人的撞上")
}

func (s *LocalStore) insert(ctx context.Context, id, username string, u localaccount.NewLocalUser) error {
	now := time.Now().UTC()
	_, err := s.exec(ctx, `
		INSERT INTO users (id, username, kind, status, created_at, updated_at, email, email_verified, display_name)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		[]any{userid.UserID(id), username, KindLocal, StatusActive, now, now, nullIfEmpty(u.Email), u.EmailVerified && u.Email != "", u.Name})
	return err
}

// emailVerifiedByAnother 要建的账号带着验证过的邮箱，而它已经是别人的。
func (s *LocalStore) emailVerifiedByAnother(ctx context.Context, u localaccount.NewLocalUser) (bool, error) {
	if u.Email == "" || !u.EmailVerified {
		return false, nil
	}
	var n int
	if err := s.db.GetContext(ctx, &n, `SELECT COUNT(*) FROM users WHERE verified_email = ?`, u.Email); err != nil {
		return false, fmt.Errorf("建本地账号撞上唯一约束，查不了是哪一个: %w", withoutValues(err))
	}
	return n > 0, nil
}

// UpdateLocalProfile 改名字。头像本地账号没有，给了也不写。
func (s *LocalStore) UpdateLocalProfile(ctx context.Context, id kernel.UserID, p localaccount.ProfileUpdate) error {
	if p.Name == nil {
		return nil
	}
	if _, err := s.update(ctx, "display_name = ?, updated_at = ?", []any{nullIfEmpty(*p.Name), time.Now().UTC()}, id); err != nil {
		return fmt.Errorf("改名字: %w", err)
	}
	return nil
}

// ============ 口令 ============

// LoadPassword 没有口令、没有这个账号时返回空记录。
func (s *LocalStore) LoadPassword(ctx context.Context, id kernel.UserID) (localaccount.PasswordRecord, error) {
	row, found, err := s.find(ctx, id)
	if !found || err != nil {
		return localaccount.PasswordRecord{}, err
	}
	noteCheckedPassword(ctx, string(id), row.PasswordHash.String)
	return localaccount.PasswordRecord{Hash: row.PasswordHash.String, MustChange: row.MustChange, ChangedAt: row.ChangedAt.Time}, nil
}

// SavePassword 只在存着的仍是 oldHash 时写。⛔ 单条带条件的更新，按影响行数判，不能先读再写：核对旧口令与写入之间
// 隔着一次哈希与一次外部请求，这期间本人改了口令的话，先写的一方要赢。
//
// ⚠️ 修改时刻往下取整到秒：列只存到秒，交给数据库会四舍五入，可能比紧接着给这台设备建的会话还晚 ——
// 续期会拒绝「建立于改口令之前」的会话，本人改完口令，过一会儿就掉线。
func (s *LocalStore) SavePassword(ctx context.Context, id kernel.UserID, oldHash string, rec localaccount.PasswordRecord) (bool, error) {
	var changedAt any
	if !rec.ChangedAt.IsZero() {
		changedAt = rec.ChangedAt.UTC().Truncate(time.Second)
	}
	written, err := s.updateIfHashIs(ctx, oldHash, "password_hash = ?, must_change = ?, password_changed_at = ?, updated_at = ?",
		[]any{nullIfEmpty(rec.Hash), rec.MustChange, changedAt, time.Now().UTC()}, id)
	if err != nil {
		return false, fmt.Errorf("写口令: %w", err)
	}
	return written, nil
}

// UpgradePasswordHash 登录成功时把存量哈希换成现在的算法；不是改口令，修改时刻不动。
func (s *LocalStore) UpgradePasswordHash(ctx context.Context, id kernel.UserID, oldHash, newHash string) (bool, error) {
	if oldHash == "" {
		return false, nil // 没有口令就没有可升级的
	}
	written, err := s.updateIfHashIs(ctx, oldHash, "password_hash = ?", []any{newHash}, id)
	if err != nil {
		return false, fmt.Errorf("升级口令哈希: %w", err)
	}
	return written, nil
}

// RemovePassword 去掉口令；本来就没有、或没有这个账号时也算成功。
func (s *LocalStore) RemovePassword(ctx context.Context, id kernel.UserID) error {
	if _, err := s.update(ctx, "password_hash = NULL, must_change = 0, password_changed_at = NULL", nil, id); err != nil {
		return fmt.Errorf("去掉口令: %w", err)
	}
	return nil
}

// update 改这个编号的本地账号，返回影响几行。
func (s *LocalStore) update(ctx context.Context, assignment string, values []any, id kernel.UserID) (int64, error) {
	return s.exec(ctx, `UPDATE users SET `+assignment+` WHERE id = ? AND kind = ?`, append(values, storedID(id), KindLocal))
}

// updateIfHashIs 同 update，但只在存着的口令哈希就是 oldHash 时改。
//
// 按字节比较（列的排序规则不分大小写，直接比会把只差大小写的两份当成同一份）；NULL 与空串都是「没有口令」。
func (s *LocalStore) updateIfHashIs(ctx context.Context, oldHash, assignment string, values []any, id kernel.UserID) (bool, error) {
	n, err := s.exec(ctx, `UPDATE users SET `+assignment+` WHERE id = ? AND kind = ? AND BINARY COALESCE(password_hash, '') = ?`,
		append(values, storedID(id), KindLocal, oldHash))
	return n == 1, err
}

func (s *LocalStore) exec(ctx context.Context, query string, args []any) (int64, error) {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, withoutValues(err)
	}
	return res.RowsAffected()
}
