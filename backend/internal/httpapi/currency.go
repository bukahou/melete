package httpapi

import (
	"context"
	"errors"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/currency"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/localize"
	"github.com/bukahou/melete/backend/internal/question"
)

// GetBankCurrency 停用速查：停用的每样一条、带着自己做得怎样的题，改了名字的另列。
func (s *Server) GetBankCurrency(ctx context.Context, req api.GetBankCurrencyRequestObject) (api.GetBankCurrencyResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetBankCurrency")
	if err != nil {
		return nil, err
	}
	b, err := s.visibleBank(ctx, scope, req.Slug)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetBankCurrency404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("GetBankCurrency.bank", err)
	}
	items, err := s.currency.ListBankItems(ctx, b.ID)
	if err != nil {
		return nil, s.fail("GetBankCurrency", err)
	}
	out := api.BankCurrency{Retired: []api.RetiredItem{}, Renamed: []api.RenamedItem{}}
	if len(items) == 0 {
		return api.GetBankCurrency200JSONResponse(out), nil
	}
	set, err := s.questions.ListStatuses(ctx, b.ID, question.ListFilter{AccountID: accountID, WithRetired: true})
	if err != nil {
		return nil, s.fail("GetBankCurrency.status", err)
	}
	status := make(map[int64]question.Status, len(set.Items))
	for _, it := range set.Items {
		status[it.ID] = it
	}
	locale := httplocale.RequestLocale(ctx)
	out.CheckedOn = toAPIDate(&items[0].CheckedOn)
	for _, it := range items {
		if it.Kind != currency.KindRetired {
			out.Renamed = append(out.Renamed, toAPIRenamedItem(it, locale))
			continue
		}
		questions := make([]api.QuestionStatus, 0, len(it.QuestionIDs))
		for _, id := range it.QuestionIDs {
			q := status[id]
			questions = append(questions, api.QuestionStatus{Id: q.ID, ExternalNo: q.ExternalNo, LastCorrect: q.LastCorrect, Bookmarked: q.Bookmarked})
		}
		out.Retired = append(out.Retired, toAPIRetiredItem(it, questions, locale))
	}
	return api.GetBankCurrency200JSONResponse(out), nil
}

// questionCurrency 是一道题的时效；没有标记时为 nil。
func (s *Server) questionCurrency(ctx context.Context, questionID int64) (*api.QuestionCurrency, error) {
	items, err := s.currency.ListQuestionItems(ctx, questionID)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	locale := httplocale.RequestLocale(ctx)
	out := &api.QuestionCurrency{Retired: []api.RetiredNotice{}, Renamed: []api.RenamedNotice{}}
	for _, it := range items {
		if it.Kind == currency.KindRetired {
			out.Retired = append(out.Retired, toAPIRetiredNotice(it, locale))
		} else {
			out.Renamed = append(out.Renamed, toAPIRenamedNotice(it, locale))
		}
	}
	return out, nil
}

func toAPIRetiredNotice(it currency.Item, locale string) api.RetiredNotice {
	name, _ := localize.PickName(it.Name, it.Key, locale)
	return api.RetiredNotice{
		Key: it.Key, Name: name, Stage: api.RetirementStage(it.Stage),
		ClosedOn: toAPIDate(it.ClosedOn), EndedOn: toAPIDate(it.EndedOn), Replacement: pickText(it.Replacement, locale),
	}
}

func toAPIRetiredItem(it currency.Item, questions []api.QuestionStatus, locale string) api.RetiredItem {
	n := toAPIRetiredNotice(it, locale)
	key := it.Key
	out := api.RetiredItem{
		Key: n.Key, Name: n.Name, Stage: n.Stage, ClosedOn: n.ClosedOn, EndedOn: n.EndedOn, Replacement: n.Replacement,
		About: deref(pickText(it.About, locale)), Questions: questions,
		Practice: api.DrillContext{Mode: api.DrillContextModePick, RetiredItem: &key},
		Sources:  make([]string, 0, len(it.Sources)),
	}
	out.Exam.Status, out.Exam.Name = api.RetiredItemExamStatus(it.ExamStatus), nonEmpty(it.ExamName)
	for _, src := range it.Sources {
		out.Sources = append(out.Sources, src.URL)
	}
	return out
}

func toAPIRenamedNotice(it currency.Item, locale string) api.RenamedNotice {
	oldName, _ := localize.PickName(it.Name, it.Key, locale)
	newName, _ := localize.PickName(it.Replacement, it.Key, locale)
	return api.RenamedNotice{
		Key: it.Key, Kind: api.RenameKind(it.Kind), OldName: oldName, NewName: newName,
		Since: nonEmpty(it.Since), Note: pickText(it.About, locale),
	}
}

func toAPIRenamedItem(it currency.Item, locale string) api.RenamedItem {
	n := toAPIRenamedNotice(it, locale)
	return api.RenamedItem{
		Key: n.Key, Kind: n.Kind, OldName: n.OldName, NewName: n.NewName, Since: n.Since, Note: n.Note,
		QuestionCount: len(it.QuestionIDs),
	}
}

// pickText 挑一段可有可无的文字；没写时为 nil。
func pickText(texts map[string]string, locale string) *string {
	if len(texts) == 0 {
		return nil
	}
	text, _ := localize.PickName(texts, "", locale)
	return nonEmpty(text)
}

func toAPIDate(d *time.Time) *openapi_types.Date {
	if d == nil {
		return nil
	}
	return &openapi_types.Date{Time: *d}
}
