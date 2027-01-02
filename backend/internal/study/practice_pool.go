package study

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/bukahou/melete/backend/internal/currency"
	"github.com/bukahou/melete/backend/internal/userid"
)

// PracticePool 是一个账号在一个题库里练哪些题：全部，还是只练精选。
type PracticePool struct {
	// FeaturedOnly 现在是不是只练精选：账号选了，而且这个题库挑过精选
	FeaturedOnly bool
	Featured     int // 精选几题
	Questions    int // 全部几题，不含停用的
}

// LoadPracticePool 取这个账号在一个题库里练哪些题。
//
// 选择记在账号上、所有题库共用一个；没挑过精选的题库不受它影响 ⛔ 不然那里会一道题都没有。
func (s *service) LoadPracticePool(ctx context.Context, accountID userid.UserID, slug string) (PracticePool, error) {
	var row struct {
		Chosen    bool `db:"chosen"`
		Featured  int  `db:"featured"`
		Questions int  `db:"questions"`
	}
	err := s.db.GetContext(ctx, &row, `
		SELECT COALESCE((SELECT u.practice_featured FROM users u WHERE u.id = ?), 0) AS chosen,
		       COUNT(q.id) AS questions, COALESCE(SUM(q.featured), 0) AS featured
		FROM bank b LEFT JOIN question q ON q.bank_id = b.id AND `+currency.Counted("q")+`
		WHERE b.slug = ? GROUP BY b.id`, accountID, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return PracticePool{}, ErrNotFound
	}
	if err != nil {
		return PracticePool{}, fmt.Errorf("读取练哪些题: %w", err)
	}
	return PracticePool{FeaturedOnly: row.Chosen && row.Featured > 0, Featured: row.Featured, Questions: row.Questions}, nil
}

// ChoosePracticePool 记下只练精选还是练全部。⚠️ 不动 updated_at，理由同 ChooseCurrentBank。
func (s *service) ChoosePracticePool(ctx context.Context, accountID userid.UserID, featuredOnly bool) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET practice_featured = ? WHERE id = ?`, featuredOnly, accountID); err != nil {
		return fmt.Errorf("写练哪些题: %w", err)
	}
	return nil
}
