package httpapi

import (
	"context"
	"errors"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/glossary"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/localize"
)

// ListTerms 用语集目录（P9 第 6 步）。与题库同一个可见性：看不到题库 ⇒ 404（P9 #27）。
func (s *Server) ListTerms(ctx context.Context, req api.ListTermsRequestObject) (api.ListTermsResponseObject, error) {
	_, scope, err := s.viewer(ctx, "ListTerms")
	if err != nil {
		return nil, err
	}
	b, err := s.visibleBank(ctx, scope, req.Slug)
	if errors.Is(err, bank.ErrNotFound) {
		return api.ListTerms404JSONResponse{NotFoundJSONResponse: notFound("题库不存在: " + req.Slug)}, nil
	}
	if err != nil {
		return nil, s.fail("ListTerms.bank", err)
	}
	terms, err := s.glossary.ListTerms(ctx, b.ID)
	if err != nil {
		return nil, s.fail("ListTerms", err)
	}
	outline, err := bank.ParseOutline(b.Meta)
	if err != nil {
		return nil, s.fail("ListTerms.outline", err)
	}
	locale := httplocale.RequestLocale(ctx)
	out := make(api.ListTerms200JSONResponse, 0, len(terms))
	for _, t := range terms {
		one := toAPITermSummary(t)
		brief, _ := localize.PickName(t.Definition, "", locale)
		initial := t.Initial(outline.TermIndexSkip)
		one.Brief, one.Initial = nonEmpty(brief), &initial
		if cover, ok := outline.Covers[t.Category]; ok {
			one.Cover = toAPICover(&cover)
		}
		out = append(out, one)
	}
	return out, nil
}

// GetTerm 术语详情：释义 + 出题历史（题干跟界面语言走）。
func (s *Server) GetTerm(ctx context.Context, req api.GetTermRequestObject) (api.GetTermResponseObject, error) {
	_, scope, err := s.viewer(ctx, "GetTerm")
	if err != nil {
		return nil, err
	}
	d, err := s.glossary.GetTerm(ctx, req.Id, httplocale.RequestLocale(ctx))
	// ⚠️ 路径里没有题库名：取到术语后按它所属题库判断，看不到 ⇒ 与「不存在」同一个 404（P9 #27）
	if err == nil {
		if _, verr := s.visibleBank(ctx, scope, d.BankSlug); errors.Is(verr, bank.ErrNotFound) {
			err = glossary.ErrNotFound
		} else if verr != nil {
			return nil, s.fail("GetTerm.access", verr)
		}
	}
	if errors.Is(err, glossary.ErrNotFound) {
		return api.GetTerm404JSONResponse{NotFoundJSONResponse: notFound("术语不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("GetTerm", err)
	}
	sum := toAPITermSummary(d.Summary)
	out := api.GetTerm200JSONResponse{
		Id: sum.Id, Slug: sum.Slug, Names: sum.Names, Reading: sum.Reading,
		Category: sum.Category, Lead: sum.Lead, QuestionCount: sum.QuestionCount,
		BankSlug: d.BankSlug, Definition: d.Definition, Practice: termPractice(d),
	}
	for _, q := range d.Questions {
		out.Questions = append(out.Questions, struct {
			ExternalNo int    `json:"externalNo"`
			Id         int64  `json:"id"`
			Session    string `json:"session"`
			Stem       string `json:"stem"`
		}{ExternalNo: q.ExternalNo, Id: q.ID, Session: q.Session, Stem: q.Stem})
	}
	return out, nil
}

// termPractice 是练这个术语那几道题的出处。
//
// mode 用 domain 加一个 termId，⛔ 不新开一种 mode：mode 是封闭的取值，装在手机上的旧客户端读到新值会整段解不出来。
// 它们会忽略 termId、照 tagIds 去练那个考点 —— 题多一些，但还是同一块内容；所以挂不上考点的术语不给。
func termPractice(d *glossary.Detail) *api.DrillContext {
	if len(d.Questions) == 0 || len(d.TopicIDs) == 0 {
		return nil
	}
	return &api.DrillContext{Mode: api.DrillContextModeDomain, TagIds: &d.TopicIDs, TermId: &d.ID}
}

func toAPITermSummary(t glossary.Summary) api.TermSummary {
	return api.TermSummary{
		Id: t.ID, Slug: t.Slug, Names: t.Names, Reading: t.Reading,
		Category: t.Category, Lead: t.Lead, QuestionCount: t.QuestionCount,
	}
}
