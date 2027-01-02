package currency

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

// Service 是时效标记的读取入口。
type Service interface {
	// ListBankItems 取一个题库的全部条目，带着各自的题，次序同数据文件。没有标记的题库给空切片。
	ListBankItems(ctx context.Context, bankID int64) ([]Item, error)
	// ListQuestionItems 取一道题挂着的条目；没有时给空切片。
	ListQuestionItems(ctx context.Context, questionID int64) ([]Item, error)
}

type service struct {
	db  *sqlx.DB
	now func() time.Time
}

func NewService(db *sqlx.DB) Service { return &service{db: db, now: time.Now} }

const itemColumns = `ci.id, ci.item_key, ci.kind, ci.stage, ci.closed_on, ci.ended_on, ci.since, ci.name, ci.about,
	ci.replacement, ci.exam_status, ci.exam_name, ci.sources, ci.checked_on`

type itemRow struct {
	ID          int64          `db:"id"`
	Key         string         `db:"item_key"`
	Kind        Kind           `db:"kind"`
	Stage       sql.NullString `db:"stage"`
	ClosedOn    *time.Time     `db:"closed_on"`
	EndedOn     *time.Time     `db:"ended_on"`
	Since       sql.NullString `db:"since"`
	Name        []byte         `db:"name"`
	About       []byte         `db:"about"`
	Replacement []byte         `db:"replacement"`
	ExamStatus  sql.NullString `db:"exam_status"`
	ExamName    sql.NullString `db:"exam_name"`
	Sources     []byte         `db:"sources"`
	CheckedOn   time.Time      `db:"checked_on"`
}

func (r itemRow) item(today time.Time) (Item, error) {
	it := Item{
		Key: r.Key, Kind: r.Kind, Stage: stageOn(today, Stage(r.Stage.String), r.EndedOn),
		ClosedOn: r.ClosedOn, EndedOn: r.EndedOn, Since: r.Since.String,
		ExamStatus: r.ExamStatus.String, ExamName: r.ExamName.String, CheckedOn: r.CheckedOn,
		QuestionIDs: []int64{},
	}
	for column, into := range map[string]struct {
		raw []byte
		dst any
	}{
		"name": {r.Name, &it.Name}, "about": {r.About, &it.About},
		"replacement": {r.Replacement, &it.Replacement}, "sources": {r.Sources, &it.Sources},
	} {
		if into.raw == nil {
			continue
		}
		if err := json.Unmarshal(into.raw, into.dst); err != nil {
			return Item{}, fmt.Errorf("时效标记 %q 的 %s: %w", r.Key, column, err)
		}
	}
	return it, nil
}

func (s *service) items(rows []itemRow) ([]Item, error) {
	today := s.now().UTC()
	out := make([]Item, 0, len(rows))
	for _, r := range rows {
		it, err := r.item(today)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

func (s *service) ListBankItems(ctx context.Context, bankID int64) ([]Item, error) {
	var rows []itemRow
	err := s.db.SelectContext(ctx, &rows, `SELECT `+itemColumns+` FROM currency_item ci WHERE ci.bank_id = ? ORDER BY ci.sort`, bankID)
	if err != nil {
		return nil, fmt.Errorf("查询题库 %d 的时效标记: %w", bankID, err)
	}
	items, err := s.items(rows)
	if err != nil || len(items) == 0 {
		return items, err
	}
	at := make(map[int64]int, len(rows))
	for i, r := range rows {
		at[r.ID] = i
	}
	var links []struct {
		ItemID     int64 `db:"item_id"`
		QuestionID int64 `db:"question_id"`
	}
	err = s.db.SelectContext(ctx, &links, `
		SELECT qc.item_id, qc.question_id
		FROM currency_item ci
		JOIN question_currency qc ON qc.item_id = ci.id
		JOIN question q           ON q.id = qc.question_id
		WHERE ci.bank_id = ?
		ORDER BY q.session, q.external_no`, bankID)
	if err != nil {
		return nil, fmt.Errorf("查询题库 %d 时效标记的题: %w", bankID, err)
	}
	for _, l := range links {
		it := &items[at[l.ItemID]]
		it.QuestionIDs = append(it.QuestionIDs, l.QuestionID)
	}
	return items, nil
}

func (s *service) ListQuestionItems(ctx context.Context, questionID int64) ([]Item, error) {
	var rows []itemRow
	err := s.db.SelectContext(ctx, &rows, `SELECT `+itemColumns+`
		FROM question_currency qc JOIN currency_item ci ON ci.id = qc.item_id
		WHERE qc.question_id = ? ORDER BY ci.sort`, questionID)
	if err != nil {
		return nil, fmt.Errorf("查询题目 %d 的时效标记: %w", questionID, err)
	}
	return s.items(rows)
}
