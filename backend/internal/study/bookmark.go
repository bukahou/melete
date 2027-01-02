package study

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/bukahou/melete/backend/internal/userid"
)

// ErrQuestionNotFound 表示要收藏的题目不存在。
var ErrQuestionNotFound = errors.New("question not found")

// SetBookmark 收藏 / 取消收藏一题（P9 #20）。两个方向都幂等。
// ⚠️ 不建外键（TiDB 纪律）⇒ 收藏前由这里确认题目存在，⛔ 不让一个 id 随手写进表。
func (s *service) SetBookmark(ctx context.Context, accountID userid.UserID, questionID int64, on bool) error {
	if !on {
		if _, err := s.db.ExecContext(ctx,
			`DELETE FROM bookmark WHERE user_id = ? AND question_id = ?`, accountID, questionID); err != nil {
			return fmt.Errorf("取消收藏: %w", err)
		}
		return nil
	}
	var one int
	if err := s.db.GetContext(ctx, &one, `SELECT 1 FROM question WHERE id = ?`, questionID); errors.Is(err, sql.ErrNoRows) {
		return ErrQuestionNotFound
	} else if err != nil {
		return fmt.Errorf("查题目: %w", err)
	}
	// 已收藏时保留最初的收藏时间（「收藏的先后」以第一次为准）
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO bookmark (user_id, question_id, created_at) VALUES (?, ?, UTC_TIMESTAMP())
		ON DUPLICATE KEY UPDATE created_at = created_at`, accountID, questionID); err != nil {
		return fmt.Errorf("收藏: %w", err)
	}
	return nil
}

// QuestionState 是一道题上只属于本人的东西。
type QuestionState struct {
	Bookmarked bool `db:"bookmarked"`
	// LastCorrect 最近一次作答对不对；没做过时为 nil
	LastCorrect *bool `db:"last_correct"`
}

// LoadQuestionState 取一道题上只属于这个账号的东西。「最近一次」与题目列表同一个规则。
func (s *service) LoadQuestionState(ctx context.Context, accountID userid.UserID, questionID int64) (QuestionState, error) {
	var out QuestionState
	err := s.db.GetContext(ctx, &out, `
		SELECT EXISTS (SELECT 1 FROM bookmark b WHERE b.user_id = ? AND b.question_id = ?) AS bookmarked,
		       (SELECT a.correct FROM attempt a WHERE a.user_id = ? AND a.question_id = ?
		        ORDER BY a.created_at DESC, a.id DESC LIMIT 1) AS last_correct`, accountID, questionID, accountID, questionID)
	if err != nil {
		return QuestionState{}, fmt.Errorf("查本人在题目 %d 上的状态: %w", questionID, err)
	}
	return out, nil
}
