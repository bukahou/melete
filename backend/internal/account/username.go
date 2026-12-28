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

// GenerateFederatedUsername 给第三方账号造一个 username。两条登录路共用这一份规则。
//
// users.username 是 NOT NULL，而上游给的显示名可能是中文 —— 清洗后会变成空串，
// 兜底用上游的名字加 "_user"，被占了再加随机后缀。
// ⛔ 不用上游编号派生：那是身份信息，不该出现在一个会被展示的字段里；
// ⛔ 也不用邮箱 @ 前面那段：用户名别人看得到，等于把邮箱露出一半。
func GenerateFederatedUsername(provider, display string, taken func(username string) (bool, error)) (string, error) {
	base := usernameCleaner.ReplaceAllString(display, "")
	if len(base) > 32 {
		base = base[:32]
	}
	if base == "" {
		base = provider + "_user"
	}
	if used, err := taken(base); err != nil {
		return "", err
	} else if !used {
		return base, nil
	}
	// ⚠️ 只试 3 次就放弃：撞 3 次说明要么基名极其常见、要么有人在刷，
	// ⛔ 无限重试会把一次登录变成一个可被拖住的循环。
	for range 3 {
		n, err := rand.Int(rand.Reader, big.NewInt(10000))
		if err != nil {
			return "", fmt.Errorf("生成用户名后缀: %w", err)
		}
		candidate := fmt.Sprintf("%s_%04d", base, n.Int64())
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
