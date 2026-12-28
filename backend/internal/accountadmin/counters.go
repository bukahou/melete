package accountadmin

import (
	"context"
	"fmt"
	"time"

	"github.com/bukahou/akasha/pkg/idp/localaccount"
	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/account"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 登录失败的计数。表是身份内核的（idp_local_counters），它没有列出来的方法，所以在这里直接读；算不算锁着一律问内核的规则，
// ⛔ 这里不判。⚠️ 升级内核时要看一眼它有没有改这张表（建表语句的逐字比对会变红）。
//
// # 一个人会有好几条
//
// 账号维度的键是登录时提交的原文、它的规范写法、账号存着的写法，或以一个零字节开头的：
//
//	\0fold:<名字>    大小写折叠之后的
//	\0user:<编号>    没有任何可登录标识的账号
//	\0device:…       某一台登录过的设备 —— 不是人，不取
//	\0sha256:…       太长的登录名的摘要 —— 认不出是谁，不取
//
// ⚠️ 原文可能是误填进登录名的口令：对不上账号的只能给个数，⛔ 不能把它交出去显示或写进日志。

// CounterFilter 要读哪些计数。
type CounterFilter struct {
	// MinFailures 至少记着几次
	MinFailures int
	// Since 衰减的起点不早于它
	Since time.Time
}

// LoginCounter 一条登录失败的计数。
type LoginCounter struct {
	Key   string
	State localaccount.CounterState
	// LoginName 键里的登录名（去掉开头的标记）；Owner nil = 对不上任何用户名 + 密码的账号
	LoginName string
	Owner     *CounterOwner
}

// CounterOwner 计数对得上的账号。
type CounterOwner struct {
	ID                    userid.UserID
	Username, DisplayName string
}

// CounterReader 读计数，新的在前，最多 counterScanLimit 条。
type CounterReader interface {
	// AccountCounters 账号维度的；owner 不是空串时只要他的
	AccountCounters(ctx context.Context, filter CounterFilter, owner userid.UserID) ([]LoginCounter, error)
	// SourceCounters 来源维度的，键就是来源地址
	SourceCounters(ctx context.Context, filter CounterFilter) ([]LoginCounter, error)
}

// counterScanLimit 一次最多看多少条。
const counterScanLimit = 2000

// CounterStore 从数据库读。
type CounterStore struct{ db *sqlx.DB }

// NewCounterStore 构造。
func NewCounterStore(db *sqlx.DB) *CounterStore { return &CounterStore{db: db} }

var _ CounterReader = (*CounterStore)(nil)

// 名字对账号的比较交给库按 users 的排序规则做（不分大小写），与登录时找人是同一种比较；邮箱只认验证过的，登录也只认它。
const accountCounterQuery = `
SELECT c.counter_key, c.fail_count, c.first_fail_at, c.decay_from, COALESCE(c.login_name, '') AS login_name,
       u.id, COALESCE(u.username, '') AS username, COALESCE(NULLIF(u.display_name, ''), u.username, '') AS display_name
FROM (
  SELECT counter_key, fail_count, first_fail_at, decay_from,
         CONVERT(IF(LEFT(counter_key, 6) = CONCAT(CHAR(0), 'fold:'), SUBSTR(counter_key, 7), counter_key) USING utf8mb4) COLLATE utf8mb4_general_ci AS login_name,
         IF(LEFT(counter_key, 6) = CONCAT(CHAR(0), 'user:'), UNHEX(REPLACE(SUBSTR(counter_key, 7), '-', '')), NULL) AS user_id
  FROM idp_local_counters
  WHERE dimension = ? AND fail_count >= ? AND decay_from >= ?
    AND LEFT(counter_key, 8) NOT IN (CONCAT(CHAR(0), 'device:'), CONCAT(CHAR(0), 'sha256:'))
  ORDER BY decay_from DESC LIMIT ?
) c
LEFT JOIN users by_name  ON by_name.kind = ? AND by_name.username = c.login_name
LEFT JOIN users by_email ON by_email.kind = ? AND by_email.verified_email = c.login_name
LEFT JOIN users by_id    ON by_id.kind = ? AND by_id.id = c.user_id
LEFT JOIN users u        ON u.id = COALESCE(by_name.id, by_email.id, by_id.id) AND u.deleted_at IS NULL`

func (s *CounterStore) AccountCounters(ctx context.Context, filter CounterFilter, owner userid.UserID) ([]LoginCounter, error) {
	query := accountCounterQuery
	args := []any{string(localaccount.CounterLoginAccount), filter.MinFailures, filter.Since.Unix(), counterScanLimit, account.KindLocal, account.KindLocal, account.KindLocal}
	if owner != "" {
		query, args = query+" WHERE u.id = ?", append(args, owner)
	}
	return s.read(ctx, query, args)
}

func (s *CounterStore) SourceCounters(ctx context.Context, filter CounterFilter) ([]LoginCounter, error) {
	return s.read(ctx, `SELECT counter_key, fail_count, first_fail_at, decay_from, '' AS login_name, NULL AS id, '' AS username, '' AS display_name
		FROM idp_local_counters WHERE dimension = ? AND fail_count >= ? AND decay_from >= ? ORDER BY decay_from DESC LIMIT ?`,
		[]any{string(localaccount.CounterLoginSource), filter.MinFailures, filter.Since.Unix(), counterScanLimit})
}

func (s *CounterStore) read(ctx context.Context, query string, args []any) ([]LoginCounter, error) {
	var rows []struct {
		Key         []byte `db:"counter_key"`
		Failures    int    `db:"fail_count"`
		FirstFailAt int64  `db:"first_fail_at"` // 两个时刻是 Unix 秒
		DecayFrom   int64  `db:"decay_from"`
		LoginName   string `db:"login_name"`
		OwnerID     []byte `db:"id"`
		Username    string `db:"username"`
		DisplayName string `db:"display_name"`
	}
	if err := s.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("读登录失败的计数: %w", err)
	}
	out := make([]LoginCounter, len(rows))
	for i, r := range rows {
		out[i] = LoginCounter{Key: string(r.Key), LoginName: r.LoginName, State: localaccount.CounterState{
			Count: r.Failures, FirstFailAt: time.Unix(r.FirstFailAt, 0), DecayFrom: time.Unix(r.DecayFrom, 0),
		}}
		if r.OwnerID != nil {
			id, err := userid.Decode(r.OwnerID)
			if err != nil {
				return nil, fmt.Errorf("计数对上的账号编号: %w", err)
			}
			out[i].Owner = &CounterOwner{ID: userid.UserID(id), Username: r.Username, DisplayName: r.DisplayName}
		}
	}
	return out, nil
}
