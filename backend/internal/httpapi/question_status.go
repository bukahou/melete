package httpapi

import (
	"context"
	"errors"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/localize"
	"github.com/bukahou/melete/backend/internal/question"
)

// ListQuestionStatuses 一个题目集合里每道题做得怎样。过滤条件与 ListQuestions 同一套，看得到的权限也一样。
func (s *Server) ListQuestionStatuses(ctx context.Context, req api.ListQuestionStatusesRequestObject) (api.ListQuestionStatusesResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "ListQuestionStatuses")
	if err != nil {
		return nil, err
	}
	b, err := s.visibleBank(ctx, scope, req.Slug)
	if errors.Is(err, bank.ErrNotFound) {
		return api.ListQuestionStatuses404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("ListQuestionStatuses.bank", err)
	}
	p := req.Params
	f := drillQuery{
		Tag: deref(p.Tag), AnyTag: deref(p.AnyTag), WithinTag: deref(p.WithinTag), Term: deref(p.Term),
		Contested: deref(p.Contested), Bookmarked: deref(p.Bookmarked),
		Mode: string(deref(p.Mode)), Session: p.Session,
		NoFrom: deref(p.NoFrom), NoTo: deref(p.NoTo), Seed: p.Seed, Take: deref(p.Take), RetiredItem: deref(p.RetiredItem),
		Lesson: deref(p.Lesson), Featured: deref(p.Featured),
	}.filter(accountID)
	f.WithRetired = deref(p.WithRetired)
	set, err := s.questions.ListStatuses(ctx, b.ID, f)
	if err != nil {
		return nil, s.fail("ListQuestionStatuses", err)
	}
	return api.ListQuestionStatuses200JSONResponse(toAPIStatusSet(set, f.WithRetired)), nil
}

// toAPIStatusSet：placed = 停用的题也占着格子，各项另外给出自己在题目列表里的位置。
func toAPIStatusSet(set *question.StatusSet, placed bool) api.QuestionStatusSet {
	out := api.QuestionStatusSet{
		Total: set.Total, Answered: set.Answered, Correct: set.Correct, Wrong: set.Wrong,
		FirstUnseenOffset: set.FirstUnseen,
		Items:             make([]api.QuestionStatus, 0, len(set.Items)),
	}
	for _, it := range set.Items {
		status := api.QuestionStatus{Id: it.ID, ExternalNo: it.ExternalNo, LastCorrect: it.LastCorrect, Bookmarked: it.Bookmarked}
		if placed {
			status.Retired, status.Offset = trueOrAbsent(it.Offset == nil), it.Offset
		}
		out.Items = append(out.Items, status)
	}
	return out
}

func toAPITerms(terms []question.Term, locale string) []api.QuestionTerm {
	out := make([]api.QuestionTerm, 0, len(terms))
	for _, t := range terms {
		name, localized := localize.PickName(t.Names, t.Slug, locale)
		out = append(out, api.QuestionTerm{Id: t.ID, Name: name, Localized: localized})
	}
	return out
}
