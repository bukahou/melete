package lesson

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/currency"
	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/userid"
)

// Service 是课的读取入口。
type Service interface {
	// ListTasks 取一个题库的全部任务与课，带着这个账号做得怎样。没有课的题库给空切片。
	ListTasks(ctx context.Context, accountID userid.UserID, bankID int64) ([]Task, error)
	// ListQuestionLessons 取一道题挂着的课，归在的那一课排最前；没有时给空切片。
	ListQuestionLessons(ctx context.Context, questionID int64) ([]QuestionLesson, error)
	// FindTitle 取一课的名字；没有这一课时为 nil。
	FindTitle(ctx context.Context, bankID int64, key string) (map[string]string, error)
}

type service struct{ db *sqlx.DB }

func NewService(db *sqlx.DB) Service { return &service{db: db} }

func (s *service) ListTasks(ctx context.Context, accountID userid.UserID, bankID int64) ([]Task, error) {
	var rows []struct {
		ID       int64  `db:"id"`
		Code     string `db:"code"`
		Domain   int    `db:"domain"`
		Name     []byte `db:"name"`
		Key      string `db:"lesson_key"`
		Title    []byte `db:"title"`
		Scope    []byte `db:"scope"`
		Services []byte `db:"services"`
	}
	err := s.db.SelectContext(ctx, &rows, `
		SELECT l.id, t.code, t.domain, t.name, l.lesson_key, l.title, l.scope, l.services
		FROM lesson l JOIN lesson_task t ON t.bank_id = l.bank_id AND t.code = l.task_code
		WHERE l.bank_id = ? ORDER BY t.sort, l.sort`, bankID)
	if err != nil {
		return nil, fmt.Errorf("查询题库 %d 的课: %w", bankID, err)
	}
	if len(rows) == 0 {
		return []Task{}, nil
	}
	done, err := s.loadProgress(ctx, accountID, bankID)
	if err != nil {
		return nil, err
	}
	tasks := []Task{}
	for _, r := range rows {
		if len(tasks) == 0 || tasks[len(tasks)-1].Code != r.Code {
			task := Task{Code: r.Code, Domain: r.Domain}
			if err := json.Unmarshal(r.Name, &task.Name); err != nil {
				return nil, fmt.Errorf("任务 %s 的名字: %w", r.Code, err)
			}
			tasks = append(tasks, task)
		}
		one := Lesson{Key: r.Key}
		if d := done[r.ID]; d != nil {
			one.All, one.Featured = d.all, d.featured
		}
		for _, column := range []struct {
			raw []byte
			dst any
		}{{r.Title, &one.Title}, {r.Scope, &one.Scope}, {r.Services, &one.Services}} {
			if err := json.Unmarshal(column.raw, column.dst); err != nil {
				return nil, fmt.Errorf("课 %q: %w", r.Key, err)
			}
		}
		last := &tasks[len(tasks)-1]
		last.Lessons = append(last.Lessons, one)
	}
	return tasks, nil
}

type lessonProgress struct{ all, featured Progress }

// loadProgress 数每一课的题做得怎样（课的 id → 合计）。一条查询取完每道题，次序同题目列表。
func (s *service) loadProgress(ctx context.Context, accountID userid.UserID, bankID int64) (map[int64]*lessonProgress, error) {
	var rows []struct {
		LessonID int64        `db:"lesson_id"`
		Featured bool         `db:"featured"`
		Correct  sql.NullBool `db:"correct"`
	}
	err := s.db.SelectContext(ctx, &rows, `
		SELECT lq.lesson_id, q.featured, la.correct
		FROM question q
		JOIN lesson_question lq ON lq.question_id = q.id AND lq.is_main = 1
		LEFT JOIN (`+question.LatestAttempts+`) la ON la.question_id = q.id
		WHERE q.bank_id = ? AND `+currency.Counted("q")+`
		ORDER BY `+question.BrowseOrder, accountID, bankID)
	if err != nil {
		return nil, fmt.Errorf("查询题库 %d 各课的作答: %w", bankID, err)
	}
	out := map[int64]*lessonProgress{}
	for _, r := range rows {
		one := out[r.LessonID]
		if one == nil {
			one = &lessonProgress{}
			out[r.LessonID] = one
		}
		one.all.add(r.Correct.Valid, r.Correct.Bool)
		if r.Featured {
			one.featured.add(r.Correct.Valid, r.Correct.Bool)
		}
	}
	return out, nil
}

func (s *service) ListQuestionLessons(ctx context.Context, questionID int64) ([]QuestionLesson, error) {
	var rows []struct {
		Key   string `db:"lesson_key"`
		Title []byte `db:"title"`
		Main  bool   `db:"is_main"`
	}
	err := s.db.SelectContext(ctx, &rows, `
		SELECT l.lesson_key, l.title, lq.is_main
		FROM lesson_question lq JOIN lesson l ON l.id = lq.lesson_id
		WHERE lq.question_id = ? ORDER BY lq.is_main DESC, l.sort`, questionID)
	if err != nil {
		return nil, fmt.Errorf("查询题目 %d 的课: %w", questionID, err)
	}
	out := make([]QuestionLesson, 0, len(rows))
	for _, r := range rows {
		one := QuestionLesson{Key: r.Key, Main: r.Main}
		if err := json.Unmarshal(r.Title, &one.Title); err != nil {
			return nil, fmt.Errorf("课 %q 的名字: %w", r.Key, err)
		}
		out = append(out, one)
	}
	return out, nil
}

func (s *service) FindTitle(ctx context.Context, bankID int64, key string) (map[string]string, error) {
	var raw []byte
	err := s.db.GetContext(ctx, &raw, `SELECT title FROM lesson WHERE bank_id = ? AND lesson_key = ?`, bankID, key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("查询课 %q: %w", key, err)
	}
	var title map[string]string
	if err := json.Unmarshal(raw, &title); err != nil {
		return nil, fmt.Errorf("课 %q 的名字: %w", key, err)
	}
	return title, nil
}
