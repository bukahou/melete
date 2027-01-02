package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/glossary"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/localize"
	"github.com/bukahou/melete/backend/internal/study"
	"github.com/bukahou/melete/backend/internal/topiccover"
	"github.com/bukahou/melete/backend/internal/topicmap"
	"github.com/bukahou/melete/backend/internal/userid"
)

const (
	// homeHighlights 首页大图上最多轮换几项
	homeHighlights = 5
	// homeOpenSets 做到一半的最多列几组
	homeOpenSets = 6
	// homeSetScan 往回看最近练过的几批题，从里面找做到一半的。每看一批要取一次它的题目集合，所以有上限
	homeSetScan = 12
)

// GetMyHome 首页要的那几组内容。知识地图只算一次，大图、先补、还没开始的都从同一份里挑。
func (s *Server) GetMyHome(ctx context.Context, req api.GetMyHomeRequestObject) (api.GetMyHomeResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyHome")
	if err != nil {
		return nil, err
	}
	slug, err := s.currentBank(ctx, accountID, scope, req.Params.Bank)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetMyHome404JSONResponse{NotFoundJSONResponse: notFound("题库不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("GetMyHome.banks", err)
	}
	m, err := s.studies.LoadTopicMap(ctx, accountID, slug)
	if err != nil {
		return nil, s.fail("GetMyHome.map", err)
	}
	pool, err := s.loadPracticePool(ctx, accountID, slug, deref(req.Params.PracticePool))
	if err != nil {
		return nil, s.fail("GetMyHome.pool", err)
	}
	sets, err := s.loadOpenSets(ctx, accountID, slug, pool)
	if err != nil {
		return nil, s.fail("GetMyHome.sets", err)
	}
	return api.GetMyHome200JSONResponse(toAPIHome(ctx, m, sets, pool)), nil
}

// openSet 是做到一半的一组题。
type openSet struct {
	context  api.DrillContext
	topicID  int64 // 只练一个考点的集合是哪个考点；不是这种集合时为 0
	last     study.PracticedSet
	offset   int
	total    int
	termName string
	// lessonTitle 按课练时那一课的名字
	lessonTitle string
}

// loadOpenSets 从最近练过的几批题里找出还没做完的。重建不出集合的出处跳过，规则同 loadCursor。
//
// 出处按现在练全部还是只练精选改过，位置与题数跟着改过的算：同一批题换个范围接着做，⛔ 不是两批。
func (s *Server) loadOpenSets(ctx context.Context, accountID userid.UserID, slug string, pool practicePool) ([]openSet, error) {
	recent, err := s.studies.LoadPracticedSets(ctx, accountID, slug, homeSetScan)
	if err != nil || len(recent) == 0 {
		return nil, err
	}
	b, err := s.banks.FindBank(ctx, slug)
	if err != nil {
		return nil, err
	}
	var out []openSet
	listed := map[string]bool{}
	for _, r := range recent {
		if len(out) == homeOpenSets {
			break
		}
		var c api.DrillContext
		if json.Unmarshal([]byte(r.Context), &c) != nil {
			continue
		}
		c, ok := pool.apply(c)
		if !ok {
			continue
		}
		d, ok := drillQueryFromContext(c)
		if !ok {
			continue
		}
		d = d.normalized()
		key, err := json.Marshal(d)
		if err != nil {
			return nil, fmt.Errorf("比较题目集合: %w", err)
		}
		if listed[string(key)] { // 新旧两种出处指的是同一批题
			continue
		}
		listed[string(key)] = true
		offset, total, err := s.questions.LocateAfter(ctx, b.ID, d.filter(accountID), r.LastQuestionID)
		if err != nil {
			return nil, err
		}
		if total == 0 && pool.FeaturedOnly && d.Mode == "" { // 这一批里一道精选都没有：照旧接着做全部的
			c, _ = practicePool{}.apply(c)
			d.Featured = false
			if offset, total, err = s.questions.LocateAfter(ctx, b.ID, d.filter(accountID), r.LastQuestionID); err != nil {
				return nil, err
			}
		}
		if offset >= total { // 做到最后一题了，或者会缩短的集合已经空了
			continue
		}
		set := openSet{context: c, last: r, offset: offset, total: total}
		if len(d.AnyTag) == 1 {
			set.topicID = d.AnyTag[0]
		}
		if d.Term != 0 {
			if set.termName, err = s.termName(ctx, slug, d.Term); err != nil {
				return nil, err
			}
		}
		if d.Lesson != "" {
			if set.lessonTitle, err = s.lessonTitle(ctx, b.ID, d.Lesson); err != nil {
				return nil, err
			}
		}
		out = append(out, set)
	}
	return out, nil
}

// termName 取术语的名字。出处是客户端写进来的：不在这个题库里的、已经删掉的，一律当作没有名字。
func (s *Server) termName(ctx context.Context, slug string, termID int64) (string, error) {
	locale := httplocale.RequestLocale(ctx)
	term, err := s.glossary.GetTerm(ctx, termID, locale)
	if errors.Is(err, glossary.ErrNotFound) || (err == nil && term.BankSlug != slug) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	name, _ := localize.PickName(term.Names, term.Slug, locale)
	return name, nil
}

func toAPIHome(ctx context.Context, m *study.TopicMap, sets []openSet, pool practicePool) api.Home {
	locale := httplocale.RequestLocale(ctx)
	rest := restTopics.in(ctx)
	out := api.Home{
		BankSlug:   m.BankSlug,
		Highlights: []api.HomeHighlight{},
		OpenSets:   make([]api.OpenSet, 0, len(sets)),
		Reinforce:  api.HomeReinforce{Basis: api.HomeReinforceBasis(m.Basis), Topics: toAPICells(m.Ranked, rest, locale)},
		Unstarted:  toAPICells(m.Unstarted, rest, locale),
		Map:        toAPITopicMap(ctx, m),
	}
	if pool.known {
		out.PracticePool = new(pool.toAPI())
	}
	for _, set := range sets {
		out.OpenSets = append(out.OpenSets, toAPIOpenSet(m, set, locale))
	}
	highlight := func(reason api.HomeHighlightReason, cell topicmap.Cell, section topicmap.Label) api.HomeHighlight {
		h := api.HomeHighlight{Reason: reason, Topic: &toAPICells([]topicmap.Cell{cell}, rest, locale)[0], Summary: pickSummary(cell, locale)}
		name, _ := pickLabel(section, locale)
		h.GroupName = nonEmpty(name)
		return h
	}
	var resumed []int64
	if len(sets) > 0 {
		h := api.HomeHighlight{Reason: api.HighlightResume}
		if cell, section, ok := m.Topic(sets[0].topicID); ok {
			h = highlight(api.HighlightResume, cell, section)
			resumed = append(resumed, sets[0].topicID)
		}
		h.Set, h.Context, h.Offset, h.PracticeCount = &out.OpenSets[0], sets[0].context, sets[0].offset, &sets[0].total
		out.Highlights = append(out.Highlights, h)
	}
	for _, picked := range m.Highlights(homeHighlights-len(out.Highlights), resumed...) {
		h := highlight(api.HomeHighlightReason(picked.Reason), picked.Cell, picked.Section)
		var count int
		h.Context, count = practiceContext(picked, pool)
		h.PracticeCount = &count
		out.Highlights = append(out.Highlights, h)
	}
	return out
}

// practiceContext 决定大图上的按钮从哪批题开始，和那一批有几题：
// 要补的、快拿稳的先重做错的，没有错的就做没做过的；其余从头做。只练精选时在这个考点的精选里这样挑。
func practiceContext(h topicmap.Highlight, pool practicePool) (api.DrillContext, int) {
	pool, marks := pool.forTopic(h.Cell)
	topicID := h.Cell.Tags[0].ID
	picked, count := wholeTopic(topicID), len(marks)
	if h.Reason == topicmap.ReasonWeak || h.Reason == topicmap.ReasonAlmost {
		if wrong, unseen := strings.Count(marks, string(topicmap.MarkWrong)), strings.Count(marks, string(topicmap.MarkUnseen)); wrong > 0 {
			picked, count = topicSubset(topicID, api.DrillContextStatusWrong), wrong
		} else if unseen > 0 {
			picked, count = topicSubset(topicID, api.DrillContextStatusUnseen), unseen
		}
	}
	picked, _ = pool.apply(picked)
	return picked, count
}

// wholeTopic 是一个考点的全部题；topicSubset 是其中上次做错的、没做过的那些。
func wholeTopic(topicID int64) api.DrillContext {
	return api.DrillContext{Mode: api.DrillContextModeDomain, TagIds: &[]int64{topicID}}
}

func topicSubset(topicID int64, status api.DrillContextStatus) api.DrillContext {
	return api.DrillContext{Mode: api.DrillContextModePick, Status: &status, TagIds: &[]int64{topicID}}
}

func toAPIOpenSet(m *study.TopicMap, set openSet, locale string) api.OpenSet {
	out := api.OpenSet{Context: set.context, LastAt: set.last.LastAt, Offset: set.offset, Total: set.total, Tags: []api.Tag{}}
	if set.termName != "" {
		out.TermName = &set.termName
	}
	out.LessonTitle = nonEmpty(set.lessonTitle)
	known := make(map[int64]study.TagRef, len(m.Tags))
	for _, t := range m.Tags {
		known[t.ID] = t
	}
	mentioned := append(append([]int64{}, deref(set.context.TagIds)...), deref(set.context.WithinTagIds)...)
	if set.context.TagId != nil {
		mentioned = append(mentioned, *set.context.TagId)
	}
	for _, id := range mentioned {
		t, ok := known[id]
		if !ok {
			continue
		}
		tag := toAPITag(t.ID, t.Type, t.Value, nullableText(t.I18n), locale)
		if cell, _, ok := m.Topic(id); ok {
			tag.Cover = toAPICover(cell.Cover)
		}
		out.Tags = append(out.Tags, tag)
	}
	if cell, _, ok := m.Topic(set.topicID); ok {
		out.Cover = toAPICover(cell.Cover)
	} else if set.last.Topic != nil {
		if cell, _, ok := m.Topic(set.last.Topic.ID); ok {
			out.Cover = toAPICover(cell.Cover)
		}
	}
	return out
}

// attachCovers 给考点标签补上封面。meta 是题库的元数据列。
func attachCovers(tags []api.Tag, meta *string) error {
	outline, err := bank.ParseOutline(meta)
	if err != nil {
		return err
	}
	for i, t := range tags {
		if cover, ok := outline.Covers[t.Value]; ok && t.Type == api.TagTypeTopic {
			tags[i].Cover = toAPICover(&cover)
		}
	}
	return nil
}

// topicCovers 是一个题库的考点封面（考点标签的 value → 封面）。
func (s *Server) topicCovers(ctx context.Context, slug string) (map[string]topiccover.Cover, error) {
	b, err := s.banks.FindBank(ctx, slug)
	if err != nil {
		return nil, err
	}
	outline, err := bank.ParseOutline(b.Meta)
	return outline.Covers, err
}

func toAPICover(c *topiccover.Cover) *api.TopicCover {
	if c == nil {
		return nil
	}
	return &api.TopicCover{Motif: c.Motif, Hue: c.Hue, Seed: c.Seed}
}
