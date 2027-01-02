package httpapi

import (
	"context"
	"errors"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/localize"
	"github.com/bukahou/melete/backend/internal/study"
	"github.com/bukahou/melete/backend/internal/topicmap"
)

// restTopics 零碎的考点并成的那一类、那一格叫什么。
var restTopics = phrase{"其他", "その他"}

// GetMyTopicMap 知识地图：大类 › 考点，每格多大、掌握得怎样；另有最该先补的几块与各考纲域做了多少。
func (s *Server) GetMyTopicMap(ctx context.Context, req api.GetMyTopicMapRequestObject) (api.GetMyTopicMapResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyTopicMap")
	if err != nil {
		return nil, err
	}
	slug, err := s.currentBank(ctx, accountID, scope, req.Params.Bank)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetMyTopicMap404JSONResponse{NotFoundJSONResponse: notFound("题库不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("GetMyTopicMap.banks", err)
	}
	m, err := s.studies.LoadTopicMap(ctx, accountID, slug)
	if err != nil {
		return nil, s.fail("GetMyTopicMap", err)
	}
	return api.GetMyTopicMap200JSONResponse(toAPITopicMap(ctx, m)), nil
}

// toAPITopicMap 按请求的语言挑好每个名字。次序与档位是 topicmap 定的，这里 ⛔ 不动。
func toAPITopicMap(ctx context.Context, m *study.TopicMap) api.TopicMap {
	locale := httplocale.RequestLocale(ctx)
	rest := restTopics.in(ctx)
	out := api.TopicMap{
		BankSlug: m.BankSlug,
		Groups:   make([]api.TopicMapGroup, 0, len(m.Groups)),
		Weakest:  api.TopicMapWeakest{Basis: api.TopicMapWeakestBasis(m.Basis), Topics: toAPICells(m.Weakest, rest, locale)},
		Domains:  make([]api.TopicMapDomain, 0, len(m.Domains)),
	}
	for _, g := range m.Groups {
		tagIDs, topics, questions, seen := g.TagIDs(), g.TopicCount(), g.Questions, g.Seen
		one := api.TopicMapGroup{
			Localized: true, Topics: toAPICells(g.Cells, rest, locale), Cover: toAPICover(g.Cover),
			TagIds: &tagIDs, TopicCount: &topics, QuestionCount: &questions, SeenCount: &seen,
		}
		for i, c := range g.Cells {
			one.Topics[i].Marks = &c.Marks
		}
		if g.Rest {
			one.Name = &rest
		} else if name, localized := pickLabel(g.Label, locale); name != "" {
			one.Name, one.Localized = &name, localized
		}
		out.Groups = append(out.Groups, one)
	}
	for _, d := range m.Domains {
		name, localized := localize.PickName(d.Tag.Names, d.Tag.Value, locale)
		out.Domains = append(out.Domains, api.TopicMapDomain{
			TagId: d.Tag.ID, Name: name, Localized: localized, QuestionCount: d.Questions, SeenCount: d.Seen,
		})
	}
	return out
}

func toAPICells(cells []topicmap.Cell, rest, locale string) []api.TopicMapTopic {
	out := make([]api.TopicMapTopic, 0, len(cells))
	for _, c := range cells {
		one := api.TopicMapTopic{
			TagIds: make([]int64, 0, len(c.Tags)), Merged: c.Merged,
			QuestionCount: c.Questions, SeenCount: c.Seen, WrongCount: c.Wrong(), Level: c.Level(),
			Cover: toAPICover(c.Cover),
		}
		if c.Seen > 0 {
			rate := study.PercentRate(c.Correct, c.Seen)
			one.Rate = &rate
		}
		for _, t := range c.Tags {
			one.TagIds = append(one.TagIds, t.ID)
		}
		if c.ShortName != "" {
			one.ShortName = &c.ShortName
		}
		switch {
		case !c.Merged:
			one.Name, one.Localized = localize.PickName(c.Tags[0].Names, c.Tags[0].Value, locale)
		case len(c.Label.Names) > 0 || c.Label.Value != "":
			one.Name, one.Localized = pickLabel(c.Label, locale)
		default:
			one.Name, one.Localized = rest, true
		}
		out = append(out, one)
	}
	return out
}

func pickLabel(l topicmap.Label, locale string) (string, bool) {
	return localize.PickName(l.Names, l.Value, locale)
}
