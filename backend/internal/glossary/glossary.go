// Package glossary 是用语集（P9 第 6 步，裁决 #5）。
//
// 术语由生成管道从题目里抽出（2026-10-08 用户裁定「从题目里抽」），一个题库一套；
// term_question 记录「这个词在哪些题考过」（it-pass 的出題歴）。
// 本包只读 —— 内容由 pipeline 的 load 写入，应用侧不改术语。
package glossary

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/currency"
)

// ErrNotFound 表示术语不存在。
var ErrNotFound = errors.New("term not found")

// Summary 是目录里的一条。目录一次给全（前端本地即时检索），所以题目不在里面。
type Summary struct {
	ID            int64             `db:"id"`
	Slug          string            `db:"slug"`
	Names         map[string]string `db:"-"`
	NamesRaw      []byte            `db:"names"`
	Reading       *string           `db:"reading"`
	Category      string            `db:"category"`
	Lead          bool              `db:"is_lead"` // 分类的主条目（EC2 分类里的「Amazon EC2」）
	QuestionCount int               `db:"question_count"`
	Definition    map[string]string `db:"-"` // 语言 → 一两句的释义
	DefRaw        []byte            `db:"definition"`
}

// QuestionRef 是「在哪些题出过」的一条。
type QuestionRef struct {
	ID         int64  `db:"id"`
	ExternalNo int    `db:"external_no"`
	Session    string `db:"session"`
	Stem       string `db:"stem"`
}

// Detail 是单个术语：释义 + 出题历史。
type Detail struct {
	Summary
	BankSlug  string        `db:"bank_slug"`
	Questions []QuestionRef `db:"-"`
	// TopicIDs 是这个术语所属的考点：与分类同名的那一个；没有就取它出现过的题里最常见的；那些题都没有考点时退到考纲域。
	// 给不认得「按术语练」的客户端当退路用。一个标签都没有时为空。
	TopicIDs []int64 `db:"-"`
}

// Service 是用语集的门面。
type Service interface {
	ListTerms(ctx context.Context, bankID int64) ([]Summary, error)
	// ListTermsInCategory 是一个分类里的全部术语，考过的题多的在前。
	ListTermsInCategory(ctx context.Context, bankID int64, category string) ([]Summary, error)
	// GetTerm 的 locale 用来挑题干译文（出题历史里显示的题干）；空串 = 源语言。
	GetTerm(ctx context.Context, id int64, locale string) (*Detail, error)
}

type service struct{ db *sqlx.DB }

func NewService(db *sqlx.DB) Service { return &service{db: db} }

func (s *service) ListTerms(ctx context.Context, bankID int64) ([]Summary, error) {
	return s.listSummaries(ctx, `t.bank_id = ? ORDER BY t.category, t.slug`, bankID)
}

func (s *service) ListTermsInCategory(ctx context.Context, bankID int64, category string) ([]Summary, error) {
	return s.listSummaries(ctx, `t.bank_id = ? AND t.category = ? ORDER BY question_count DESC, t.is_lead DESC, t.slug`, bankID, category)
}

// questionCountExpr 是一条术语在几道题里出现过，与按术语练到的题数、出题历史列出的题是同一批。
var questionCountExpr = `(SELECT COUNT(*) FROM term_question tq JOIN question q ON q.id = tq.question_id
		        WHERE tq.term_id = t.id AND ` + currency.Counted("q") + `)`

// listSummaries 取目录里的若干条。where 是条件与次序。
func (s *service) listSummaries(ctx context.Context, where string, args ...any) ([]Summary, error) {
	out := []Summary{}
	err := s.db.SelectContext(ctx, &out, `
		SELECT t.id, t.slug, t.names, t.reading, t.category, t.is_lead, t.definition,
		       `+questionCountExpr+` AS question_count
		FROM term t WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("查询术语目录: %w", err)
	}
	for i := range out {
		out[i].Names, out[i].Definition = decode(out[i].NamesRaw), decode(out[i].DefRaw)
	}
	return out, nil
}

func (s *service) GetTerm(ctx context.Context, id int64, locale string) (*Detail, error) {
	var d Detail
	err := s.db.GetContext(ctx, &d, `
		SELECT t.id, t.slug, t.names, t.reading, t.category, t.is_lead, t.definition, b.slug AS bank_slug,
		       `+questionCountExpr+` AS question_count
		FROM term t JOIN bank b ON b.id = t.bank_id WHERE t.id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询术语 %d: %w", id, err)
	}
	d.Names, d.Definition = decode(d.NamesRaw), decode(d.DefRaw)
	// 出题历史的题干：有该语言的译文就用译文（与刷题页同一个回退规则）
	d.Questions = []QuestionRef{}
	err = s.db.SelectContext(ctx, &d.Questions, `
		SELECT q.id, q.external_no, q.session, COALESCE(qi.stem, q.stem) AS stem
		FROM term_question tq
		JOIN question q ON q.id = tq.question_id
		LEFT JOIN question_i18n qi ON qi.question_id = q.id AND qi.locale = ?
		WHERE tq.term_id = ? AND `+currency.Counted("q")+`
		ORDER BY q.session, q.external_no`, locale, id)
	if err != nil {
		return nil, fmt.Errorf("查询术语 %d 的出题历史: %w", id, err)
	}
	if d.TopicIDs, err = s.findTopic(ctx, d.Summary); err != nil {
		return nil, err
	}
	return &d, nil
}

// findTopic 见 Detail.TopicIDs。分类与标签的名字在两张表里排序规则不同，⛔ 不在 SQL 里直接比。
func (s *service) findTopic(ctx context.Context, t Summary) ([]int64, error) {
	var tags []struct {
		ID    int64  `db:"id"`
		Value string `db:"value"`
	}
	err := s.db.SelectContext(ctx, &tags, `
		SELECT tag.id, tag.value
		FROM term_question tq
		JOIN question_tag qt ON qt.question_id = tq.question_id
		JOIN tag             ON tag.id = qt.tag_id AND tag.type IN ('topic', 'domain')
		WHERE tq.term_id = ?
		GROUP BY tag.id
		ORDER BY tag.type = 'domain', COUNT(*) DESC, tag.id`, t.ID)
	if err != nil {
		return nil, fmt.Errorf("查询术语 %d 的考点: %w", t.ID, err)
	}
	for _, tag := range tags {
		if tag.Value == t.Category {
			return []int64{tag.ID}, nil
		}
	}
	if len(tags) == 0 {
		return nil, nil
	}
	return []int64{tags[0].ID}, nil
}

// decode 把 JSON 列解成 map；坏数据给空 map —— 一个术语的名字缺失不该让整页报错。
func decode(raw []byte) map[string]string {
	m := map[string]string{}
	_ = json.Unmarshal(raw, &m)
	return m
}
