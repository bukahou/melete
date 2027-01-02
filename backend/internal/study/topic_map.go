package study

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/currency"
	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/topicmap"
	"github.com/bukahou/melete/backend/internal/userid"
)

// TopicMap 是一个题库的知识地图。
type TopicMap struct {
	BankSlug string
	topicmap.Map
	// Tags 是题库的全部考点与考纲域标签，含并进别的考点的
	Tags []TagRef
}

// CurrentTag 是一个标签现在算哪个：并进别的考点的给那一个，其余（含不认得的）原样。
func (m *TopicMap) CurrentTag(id int64) int64 {
	for _, t := range m.Tags {
		if t.ID == id && t.MergedInto.Valid {
			return t.MergedInto.Int64
		}
	}
	return id
}

// LoadTopicMap 取一个题库的全部题目（上次对错与挂着的标签），交给 topicmap 整理。
//
// 「最近一次」与题目列表同一个规则（question.LatestAttempts）：地图上写还错几题，点进去就是几题。
func (s *service) LoadTopicMap(ctx context.Context, accountID userid.UserID, slug string) (*TopicMap, error) {
	var row struct {
		ID   int64          `db:"id"`
		Meta sql.NullString `db:"meta"`
	}
	err := s.db.GetContext(ctx, &row, `SELECT id, meta FROM bank WHERE slug = ?`, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询题库 %q: %w", slug, err)
	}
	outline, err := bank.ParseOutline(&row.Meta.String)
	if err != nil {
		return nil, fmt.Errorf("题库 %q: %w", slug, err)
	}
	tags, err := s.loadMapTags(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	topics, domains := mapTags(tags)
	questions, err := s.loadMapQuestions(ctx, accountID, row.ID)
	if err != nil {
		return nil, err
	}
	return &TopicMap{BankSlug: slug, Tags: tags, Map: topicmap.Build(questions, topics, domains, topicmap.Outline{
		Sections: mapSections(outline, domains), ShortNames: outline.ShortNames, Covers: outline.Covers, Summaries: outline.Summaries,
		ExamWeights: examWeights(outline, domains),
	})}, nil
}

// loadMapTags 取题库的考点与考纲域标签。
func (s *service) loadMapTags(ctx context.Context, bankID int64) ([]TagRef, error) {
	var rows []TagRef
	err := s.db.SelectContext(ctx, &rows, `
		SELECT id, type, value, i18n, merged_into FROM tag
		WHERE bank_id = ? AND type IN ('domain', 'topic') ORDER BY id`, bankID)
	if err != nil {
		return nil, fmt.Errorf("查询题库 %d 的标签: %w", bankID, err)
	}
	return rows, nil
}

func mapTags(rows []TagRef) (topics, domains []topicmap.Tag) {
	for _, r := range rows {
		if r.MergedInto.Valid { // 题都挂在规范名上
			continue
		}
		tag := topicmap.Tag{ID: r.ID, Value: r.Value}
		if r.I18n.Valid && json.Unmarshal([]byte(r.I18n.String), &tag.Names) != nil {
			tag.Names = nil // 名字不是 {语言: 名字}：退回标签的 value，⛔ 不为一个名字让整张图出不来（与其他端点的标签名同一约定）
		}
		if r.Type == "domain" {
			domains = append(domains, tag)
		} else {
			topics = append(topics, tag)
		}
	}
	return topics, domains
}

// loadMapQuestions 取题库的每道题：上次对错，和挂着的考纲域与考点。次序与题目列表相同。
//
// ⭐ 一条查询取完，⛔ 不按标签一个个查。一道题挂几个标签就有几行，在内存里收拢：
// 几个零碎的考点并成一格时，同一道题只能数一次，这件事要看得到每道题，按标签聚合过的数做不了。
func (s *service) loadMapQuestions(ctx context.Context, accountID userid.UserID, bankID int64) ([]topicmap.Question, error) {
	var rows []struct {
		QuestionID int64         `db:"question_id"`
		TagID      sql.NullInt64 `db:"tag_id"`
		Correct    sql.NullBool  `db:"correct"`
		SeenAt     sql.NullTime  `db:"created_at"`
		Featured   bool          `db:"featured"`
	}
	err := s.db.SelectContext(ctx, &rows, `
		SELECT q.id AS question_id, q.featured, tagged.tag_id, la.correct, la.created_at
		FROM question q
		LEFT JOIN (
		  SELECT qt.question_id, qt.tag_id
		  FROM tag t JOIN question_tag qt ON qt.tag_id = t.id
		  WHERE t.bank_id = ? AND t.type IN ('domain', 'topic')
		) tagged ON tagged.question_id = q.id
		LEFT JOIN (`+question.LatestAttempts+`) la ON la.question_id = q.id
		WHERE q.bank_id = ? AND `+currency.Counted("q")+`
		ORDER BY `+question.BrowseOrder, bankID, accountID, bankID)
	if err != nil {
		return nil, fmt.Errorf("查询题库 %d 每道题的作答: %w", bankID, err)
	}
	var out []topicmap.Question
	at := map[int64]int{}
	for _, r := range rows {
		i, ok := at[r.QuestionID]
		if !ok {
			i = len(out)
			at[r.QuestionID] = i
			out = append(out, topicmap.Question{Seen: r.Correct.Valid, Correct: r.Correct.Bool, SeenAt: r.SeenAt.Time, Featured: r.Featured})
		}
		if r.TagID.Valid {
			out[i].TagIDs = append(out[i].TagIDs, r.TagID.Int64)
		}
	}
	return out, nil
}

func examWeights(o bank.Outline, domains []topicmap.Tag) map[string]float64 {
	out := map[string]float64{}
	for _, d := range domains {
		if weight, ok := o.ExamWeight(d.Value); ok {
			out[d.Value] = weight
		}
	}
	return out
}

// mapSections 决定地图按什么分大类：题库有自己的大类就用它；没有而考点挂在考纲域下的，按考纲域分；都没有就不分。
func mapSections(o bank.Outline, domains []topicmap.Tag) []topicmap.Section {
	var out []topicmap.Section
	if len(o.Families) > 0 {
		for _, f := range o.Families {
			out = append(out, topicmap.Section{Label: topicmap.Label{Names: f.Names}, Topics: f.Topics})
		}
		return out
	}
	names := make(map[string]map[string]string, len(domains))
	for _, d := range domains {
		names[d.Value] = d.Names
	}
	for _, d := range o.Tree {
		out = append(out, topicmap.Section{Label: topicmap.Label{Names: names[d.Domain], Value: d.Domain}, Topics: d.Topics()})
	}
	return out
}
