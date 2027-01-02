package study

import (
	"context"
	"fmt"
	"time"

	"github.com/bukahou/melete/backend/internal/currency"
	"github.com/bukahou/melete/backend/internal/expectedscore"
	"github.com/bukahou/melete/backend/internal/userid"
)

// loadAttemptHistory 取一个账号在某题库的全部作答（停用的题除外），按先后排列，供估计预计正确率。
//
// 估计要逐题看「与上一次隔了多久」，并在两个时刻各算一遍。把三列取回来在内存里算：
// 规则只有 expectedscore 里那一份，⛔ 不用 SQL 的窗口函数再写一遍。
//
// ⚠️ 先后按 created_at 排，id 只作同一秒内的次序：TiDB 的 auto_increment 各节点各持一段，id 大 ≠ 写得晚。
func (s *service) loadAttemptHistory(ctx context.Context, accountID userid.UserID, slug string) ([]expectedscore.Attempt, error) {
	rows := []struct {
		QuestionID int64     `db:"question_id"`
		Correct    bool      `db:"correct"`
		CreatedAt  time.Time `db:"created_at"`
	}{}
	err := s.db.SelectContext(ctx, &rows, `
		SELECT a.question_id, a.correct, a.created_at
		FROM attempt a
		JOIN question q ON q.id = a.question_id
		JOIN bank b     ON b.id = q.bank_id AND b.slug = ?
		WHERE a.user_id = ? AND `+currency.Counted("q")+`
		ORDER BY a.created_at, a.id`, slug, accountID)
	if err != nil {
		return nil, fmt.Errorf("取作答历史: %w", err)
	}
	history := make([]expectedscore.Attempt, len(rows))
	for i, r := range rows {
		history[i] = expectedscore.Attempt{QuestionID: r.QuestionID, Correct: r.Correct, At: r.CreatedAt}
	}
	return history, nil
}
