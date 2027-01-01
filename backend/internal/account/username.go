package account

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"regexp"

	"github.com/jmoiron/sqlx"
)

var usernameCleaner = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

// localUsernamePrefix 邮箱 + 密码的账号，名字里没有能用的字符时，用户名从它起。
const localUsernamePrefix = "local"

// GenerateUsername 给新账号造一个 username：内部的唯一值，不显示、不能登录。三条建号的路（两种第三方登录、注册）共用这一份规则。
//
// users.username 是 NOT NULL，而显示名可能是中文 —— 清洗后会变成空串，兜底用 source（哪个上游，或 local）加 "_user"，
// 被占了再加随机后缀。
// ⛔ 不用上游编号、也不用邮箱 @ 前面那段派生：这一列不加防护，等于把它们另存了一份。
func GenerateUsername(source, display string, taken func(username string) (bool, error)) (string, error) {
	base := usernameCleaner.ReplaceAllString(display, "")
	if len(base) > 32 {
		base = base[:32]
	}
	if base == "" {
		base = source + "_user"
	}
	if used, err := taken(base); err != nil {
		return "", err
	} else if !used {
		return base, nil
	}
	// 后缀 8 位：名字是中日文的都从同一个词起，位数少了，人一多就每次都撞。
	// ⚠️ 只试 3 次就放弃，⛔ 无限重试会把一次登录变成一个可被拖住的循环。
	for range 3 {
		n, err := rand.Int(rand.Reader, big.NewInt(100_000_000))
		if err != nil {
			return "", fmt.Errorf("生成用户名后缀: %w", err)
		}
		candidate := fmt.Sprintf("%s_%08d", base, n.Int64())
		if used, err := taken(candidate); err != nil {
			return "", err
		} else if !used {
			return candidate, nil
		}
	}
	return "", errors.New("用户名生成冲突次数过多，请重试登录")
}

// usernameTaken 用户名有没有人用。所有账号都算，包括软删的：唯一约束不看这些。
func usernameTaken(ctx context.Context, db *sqlx.DB, name string) (bool, error) {
	var one int
	err := db.GetContext(ctx, &one, `SELECT 1 FROM users WHERE username = ?`, name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("查用户名是否占用: %w", err)
	}
	return true, nil
}
