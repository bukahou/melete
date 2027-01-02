package study

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/userid"
)

// PracticedSet 是练过的一批题（作答的出处），和在它里面最近一次作答。
type PracticedSet struct {
	Context        string    `db:"context"`
	LastQuestionID int64     `db:"question_id"`
	LastAt         time.Time `db:"created_at"`
	// Topic 是最近那道题的主要考点；那道题没挂考点时为 nil
	Topic *TagRef `db:"-"`
}

// practicedAttemptLimit 往回看多少条作答来找练过哪几批题。
const practicedAttemptLimit = 1000

// LoadPracticedSets 取一个题库里最近练过的几批题，最近的在前，同一个出处只列一次。
//
// 出处原样给回去：它指的是哪些题、做到第几题，由认得出处的那一层（httpapi/drill.go）去解。
// 调用方负责确认题库对这个账号可见。
func (s *service) LoadPracticedSets(ctx context.Context, accountID userid.UserID, slug string, limit int) ([]PracticedSet, error) {
	var rows []PracticedSet
	err := s.db.SelectContext(ctx, &rows, `
		SELECT a.question_id, a.context, a.created_at
		FROM attempt a
		JOIN question q ON q.id = a.question_id
		JOIN bank b     ON b.id = q.bank_id AND b.slug = ?
		WHERE a.user_id = ? AND a.context IS NOT NULL AND `+resumable("a")+`
		ORDER BY a.created_at DESC, a.id DESC LIMIT ?`, slug, accountID, practicedAttemptLimit)
	if err != nil {
		return nil, fmt.Errorf("查询练过的题目集合: %w", err)
	}
	sets := latestPerContext(rows, limit)
	return sets, s.attachMainTopics(ctx, sets)
}

// latestPerContext 每个出处只留最近一条。rows 从新到旧。
func latestPerContext(rows []PracticedSet, limit int) []PracticedSet {
	out := []PracticedSet{}
	seen := map[string]bool{}
	for _, r := range rows {
		if len(out) == limit {
			break
		}
		if !seen[r.Context] {
			seen[r.Context] = true
			out = append(out, r)
		}
	}
	return out
}

// attachMainTopics 给每一批补上最近那道题的主要考点：权重最高的，与题目详情里考点的次序同一个规则。
func (s *service) attachMainTopics(ctx context.Context, sets []PracticedSet) error {
	if len(sets) == 0 {
		return nil
	}
	ids := make([]int64, len(sets))
	for i, set := range sets {
		ids[i] = set.LastQuestionID
	}
	query, args, err := sqlx.In(`
		SELECT qt.question_id, t.id, t.type, t.value, t.i18n
		FROM question_tag qt JOIN tag t ON t.id = qt.tag_id AND t.type = 'topic'
		WHERE qt.question_id IN (?)
		ORDER BY qt.question_id, qt.weight DESC, t.value, t.id`, ids)
	if err != nil {
		return fmt.Errorf("拼主要考点查询: %w", err)
	}
	var rows []struct {
		QuestionID int64 `db:"question_id"`
		TagRef
	}
	if err := s.db.SelectContext(ctx, &rows, s.db.Rebind(query), args...); err != nil {
		return fmt.Errorf("查询主要考点: %w", err)
	}
	main := map[int64]*TagRef{}
	for _, r := range rows {
		if main[r.QuestionID] == nil {
			main[r.QuestionID] = &r.TagRef
		}
	}
	for i := range sets {
		sets[i].Topic = main[sets[i].LastQuestionID]
	}
	return nil
}
