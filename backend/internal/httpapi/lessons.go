package httpapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/lesson"
	"github.com/bukahou/melete/backend/internal/localize"
	"github.com/bukahou/melete/backend/internal/study"
)

// GetBankLessons 一个题库的课，照考纲域 → 任务 → 课。
func (s *Server) GetBankLessons(ctx context.Context, req api.GetBankLessonsRequestObject) (api.GetBankLessonsResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetBankLessons")
	if err != nil {
		return nil, err
	}
	b, err := s.visibleBank(ctx, scope, req.Slug)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetBankLessons404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("GetBankLessons.bank", err)
	}
	tasks, err := s.lessons.ListTasks(ctx, accountID, b.ID)
	if err != nil {
		return nil, s.fail("GetBankLessons", err)
	}
	domains, err := s.banks.ListTags(ctx, b.Slug, "domain")
	if err != nil {
		return nil, s.fail("GetBankLessons.domains", err)
	}
	pool, err := s.loadPracticePool(ctx, accountID, b.Slug, true)
	if err != nil {
		return nil, s.fail("GetBankLessons.pool", err)
	}
	return api.GetBankLessons200JSONResponse{
		Domains: toAPILessonDomains(tasks, domains, pool, httplocale.RequestLocale(ctx)), PracticePool: pool.toAPI(),
	}, nil
}

func toAPILessonDomains(tasks []lesson.Task, domains []bank.Tag, pool practicePool, locale string) []api.LessonDomain {
	tags := make(map[string]bank.Tag, len(domains))
	for _, d := range domains {
		tags[d.Value] = d
	}
	out := []api.LessonDomain{}
	for _, t := range tasks {
		tag := tags[fmt.Sprintf("domain-%d", t.Domain)]
		if len(out) == 0 || out[len(out)-1].Number != t.Domain {
			name, _ := localize.PickName(deref(parseI18n(tag.I18n)), tag.Value, locale)
			out = append(out, api.LessonDomain{Number: t.Domain, Name: name, Tasks: []api.LessonTask{}})
		}
		task := api.LessonTask{Code: t.Code, Lessons: make([]api.Lesson, 0, len(t.Lessons))}
		task.Name, _ = localize.PickName(t.Name, t.Code, locale)
		for _, l := range t.Lessons {
			task.Lessons = append(task.Lessons, toAPILesson(l, tag.ID, pool, locale))
		}
		last := &out[len(out)-1]
		last.Tasks = append(last.Tasks, task)
	}
	return out
}

func toAPILesson(l lesson.Lesson, domainTag int64, pool practicePool, locale string) api.Lesson {
	out := api.Lesson{
		Key: l.Key, Services: l.Services,
		QuestionCount: l.All.Questions, FeaturedCount: l.Featured.Questions, AnsweredCount: l.All.Answered, CorrectCount: l.All.Correct,
		// tagIds 是留给不认得 lesson 的客户端的
		Practice: api.DrillContext{Mode: api.DrillContextModeDomain, TagIds: &[]int64{domainTag}, Lesson: &l.Key},
	}
	out.Title, _ = localize.PickName(l.Title, l.Key, locale)
	out.Scope, _ = localize.PickName(l.Scope, "", locale)
	if l.All.Answered > 0 {
		out.Rate = new(study.PercentRate(l.All.Correct, l.All.Answered))
	}
	offered := l.All
	if pool.FeaturedOnly && l.Featured.Questions > 0 { // 一道精选都没有的课，照旧练全部的题
		out.Practice, _ = pool.apply(out.Practice)
		offered = l.Featured
	}
	out.PracticeCount, out.PracticeOffset = offered.Questions, offered.FirstUnseen
	return out
}

// questionLessons 是一道题挂着的课，给题目详情用。
func (s *Server) questionLessons(ctx context.Context, questionID int64) (*[]api.QuestionLesson, error) {
	rows, err := s.lessons.ListQuestionLessons(ctx, questionID)
	if err != nil {
		return nil, err
	}
	out := make([]api.QuestionLesson, 0, len(rows))
	for _, l := range rows {
		title, _ := localize.PickName(l.Title, l.Key, httplocale.RequestLocale(ctx))
		out = append(out, api.QuestionLesson{Key: l.Key, Title: title, Main: l.Main})
	}
	return &out, nil
}

// lessonTitle 取一课的名字。出处是客户端写进来的：这个题库里没有的课当作没有名字。
func (s *Server) lessonTitle(ctx context.Context, bankID int64, key string) (string, error) {
	names, err := s.lessons.FindTitle(ctx, bankID, key)
	if err != nil || names == nil {
		return "", err
	}
	title, _ := localize.PickName(names, key, httplocale.RequestLocale(ctx))
	return title, nil
}
