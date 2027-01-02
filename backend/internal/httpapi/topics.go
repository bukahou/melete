package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/glossary"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/localize"
	"github.com/bukahou/melete/backend/internal/study"
	"github.com/bukahou/melete/backend/internal/topicmap"
	"github.com/bukahou/melete/backend/internal/userid"
)

const (
	// topicPageTerms 考点页上最多列几条术语
	topicPageTerms = 8
	// topicSetScan 往回看练过的几批题，从里面找按这个考点练的那一批
	topicSetScan = 200
)

// ListTopics 全部考点，按大类分好。
func (s *Server) ListTopics(ctx context.Context, req api.ListTopicsRequestObject) (api.ListTopicsResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "ListTopics")
	if err != nil {
		return nil, err
	}
	b, err := s.visibleBank(ctx, scope, req.Slug)
	if errors.Is(err, bank.ErrNotFound) {
		return api.ListTopics404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("ListTopics.bank", err)
	}
	m, err := s.studies.LoadTopicMap(ctx, accountID, b.Slug)
	if err != nil {
		return nil, s.fail("ListTopics", err)
	}
	return api.ListTopics200JSONResponse(toAPITopicCatalog(m.Map, restTopics.in(ctx), httplocale.RequestLocale(ctx))), nil
}

func toAPITopicCatalog(m topicmap.Map, rest, locale string) api.TopicCatalog {
	out := api.TopicCatalog{Groups: make([]api.TopicMapGroup, 0, len(m.Sections))}
	for _, g := range m.Sections {
		out.Groups = append(out.Groups, toAPIGroup(g, rest, locale))
		for _, c := range g.Cells {
			out.Counts.All++
			switch c.Standing() {
			case topicmap.StandingUnseen:
				out.Counts.Unseen++
			case topicmap.StandingWeak:
				out.Counts.Weak++
			case topicmap.StandingSteady:
				out.Counts.Steady++
			}
		}
	}
	return out
}

// GetTopic 一个考点的页面。
func (s *Server) GetTopic(ctx context.Context, req api.GetTopicRequestObject) (api.GetTopicResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetTopic")
	if err != nil {
		return nil, err
	}
	b, err := s.visibleBank(ctx, scope, req.Slug)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetTopic404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("GetTopic.bank", err)
	}
	m, err := s.studies.LoadTopicMap(ctx, accountID, b.Slug)
	if err != nil {
		return nil, s.fail("GetTopic.map", err)
	}
	tagID := m.CurrentTag(req.TagId)
	cell, section, ok := m.Topic(tagID)
	if !ok {
		return api.GetTopic404JSONResponse{NotFoundJSONResponse: notFound("考点不存在")}, nil
	}
	pool, err := s.loadPracticePool(ctx, accountID, b.Slug, deref(req.Params.PracticePool))
	if err != nil {
		return nil, s.fail("GetTopic.pool", err)
	}
	next, err := s.nextInTopic(ctx, accountID, b, m, cell, pool)
	if err != nil {
		return nil, s.fail("GetTopic.next", err)
	}
	terms, err := s.glossary.ListTermsInCategory(ctx, b.ID, cell.Tags[0].Value)
	if err != nil {
		return nil, s.fail("GetTopic.terms", err)
	}
	locale, rest := httplocale.RequestLocale(ctx), restTopics.in(ctx)
	narrowed, marks := pool.forTopic(cell)
	subset := func(mark rune, status api.DrillContextStatus) api.TopicSet {
		c, _ := narrowed.apply(topicSubset(tagID, status))
		return api.TopicSet{Count: strings.Count(marks, string(mark)), Context: c}
	}
	out := api.TopicPage{
		Topic:        toAPICells([]topicmap.Cell{cell}, rest, locale)[0],
		Summary:      pickSummary(cell, locale),
		SharePercent: sharePercent(cell.Questions, m.QuestionCount),
		Next:         next,
		Wrong:        subset(topicmap.MarkWrong, api.DrillContextStatusWrong),
		Unseen:       subset(topicmap.MarkUnseen, api.DrillContextStatusUnseen),
		Siblings:     toAPICells(m.Siblings(tagID), rest, locale),
		Terms:        toAPITopicTerms(terms, locale),
		TermCount:    len(terms),
	}
	out.Topic.Marks = &cell.Marks
	out.FeaturedCount = new(len(cell.FeaturedMarks))
	if pool.known {
		out.PracticeMarks = &marks
	}
	name, _ := pickLabel(section, locale)
	out.GroupName = nonEmpty(name)
	if !cell.LastAt.IsZero() {
		out.LastAt = &cell.LastAt
	}
	if len(terms) > 0 {
		out.TermCategory = &terms[0].Category
	}
	return api.GetTopic200JSONResponse(out), nil
}

// nextInTopic 决定主按钮从第几题开始。
//
// 按这个考点练过的，接在最近做的那道后面 —— 与首页「接着做」是同一个位置；
// 没按考点练过、或者上次已经走到最后一题的，从第一道没做过的开始；全做过了就从头再来。
//
// 只练精选时，位置按这个考点的精选算；之前在全部的题里练的那一批，接着做时也换成精选里的位置。
func (s *Server) nextInTopic(ctx context.Context, accountID userid.UserID, b *bank.Bank, m *study.TopicMap, cell topicmap.Cell, pool practicePool) (api.TopicNext, error) {
	pool, marks := pool.forTopic(cell)
	whole, _ := pool.apply(wholeTopic(cell.Tags[0].ID))
	if strings.Count(marks, string(topicmap.MarkUnseen)) == len(marks) {
		return api.TopicNext{Kind: api.TopicNextStart, Context: whole}, nil
	}
	set, _ := drillQueryFromContext(whole)
	want, err := json.Marshal(set.normalized())
	if err != nil {
		return api.TopicNext{}, err
	}
	recent, err := s.studies.LoadPracticedSets(ctx, accountID, b.Slug, topicSetScan)
	if err != nil {
		return api.TopicNext{}, err
	}
	for _, r := range recent {
		c, ok := currentContext(r.Context, m, pool)
		if !ok {
			continue
		}
		d, ok := drillQueryFromContext(c)
		if !ok {
			continue
		}
		if key, err := json.Marshal(d.normalized()); err != nil || !slices.Equal(key, want) {
			continue
		}
		offset, total, err := s.questions.LocateAfter(ctx, b.ID, set.filter(accountID), r.LastQuestionID)
		if err != nil {
			return api.TopicNext{}, err
		}
		if offset < total {
			return api.TopicNext{Kind: api.TopicNextResume, Context: whole, Offset: offset}, nil
		}
		break
	}
	if first := strings.IndexByte(marks, topicmap.MarkUnseen); first >= 0 {
		return api.TopicNext{Kind: api.TopicNextResume, Context: whole, Offset: first}, nil
	}
	return api.TopicNext{Kind: api.TopicNextRestart, Context: whole}, nil
}

// sharePercent 是题库里百分之几的题考到它，留一位小数。
func sharePercent(questions, all int) float32 {
	return float32(math.Round(float64(questions)*1000/float64(all)) / 10)
}

func toAPITopicTerms(terms []glossary.Summary, locale string) []api.TopicTerm {
	out := []api.TopicTerm{}
	for _, t := range terms[:min(topicPageTerms, len(terms))] {
		name, localized := localize.PickName(t.Names, t.Slug, locale)
		out = append(out, api.TopicTerm{Id: t.ID, Name: name, Localized: localized, QuestionCount: t.QuestionCount})
	}
	return out
}
