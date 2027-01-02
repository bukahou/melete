package httpapi

import (
	"context"
	"errors"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/study"
	"github.com/bukahou/melete/backend/internal/topicmap"
	"github.com/bukahou/melete/backend/internal/userid"
)

// practicePool 是「练全部还是只练精选」在适配层的样子。⭐ 哪些出处跟着它变，只看 apply 这一处。
type practicePool struct {
	study.PracticePool
	// known = 客户端认得精选。不认得的恒按全部的题给，也拿不到带 featuredOnly 的出处
	known bool
}

// loadPracticePool 取账号现在的选择。客户端没说认得精选时不查，就是练全部。
func (s *Server) loadPracticePool(ctx context.Context, accountID userid.UserID, slug string, known bool) (practicePool, error) {
	if !known {
		return practicePool{}, nil
	}
	p, err := s.studies.LoadPracticePool(ctx, accountID, slug)
	return practicePool{PracticePool: p, known: true}, err
}

// apply 按现在的选择改一个出处；ok 为假表示这个客户端用不了它。
//
// 已经定死的那几批题不跟着变：抽好的一轮随机（同一个种子换个范围就是另一批题）、按术语练、停用速查里的「就练这些」。
func (p practicePool) apply(c api.DrillContext) (_ api.DrillContext, ok bool) {
	if c.Mode == api.DrillContextModeRandom || c.TermId != nil || c.RetiredItem != nil {
		return c, p.known || !deref(c.FeaturedOnly)
	}
	c.FeaturedOnly = nil
	if p.FeaturedOnly {
		c.FeaturedOnly = new(true)
	}
	return c, true
}

// forTopic 是练一个考点时用的那一份，和要练的那批题上次做得怎样。一道精选都没有的考点不跟着变，照旧练全部的题。
func (p practicePool) forTopic(cell topicmap.Cell) (_ practicePool, marks string) {
	switch {
	case !p.FeaturedOnly:
		return p, cell.Marks
	case cell.FeaturedMarks == "":
		return practicePool{known: p.known}, cell.Marks
	default:
		return p, cell.FeaturedMarks
	}
}

func (p practicePool) toAPI() api.PracticePool {
	return api.PracticePool{FeaturedOnly: p.FeaturedOnly, FeaturedCount: p.Featured, QuestionCount: p.Questions}
}

func (s *Server) GetMyPracticePool(ctx context.Context, req api.GetMyPracticePoolRequestObject) (api.GetMyPracticePoolResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "GetMyPracticePool")
	if err != nil {
		return nil, err
	}
	slug, err := s.currentBank(ctx, accountID, scope, req.Params.Bank)
	if errors.Is(err, bank.ErrNotFound) {
		return api.GetMyPracticePool404JSONResponse{NotFoundJSONResponse: notFound("题库不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("GetMyPracticePool.banks", err)
	}
	pool, err := s.loadPracticePool(ctx, accountID, slug, true)
	if err != nil {
		return nil, s.fail("GetMyPracticePool", err)
	}
	return api.GetMyPracticePool200JSONResponse(pool.toAPI()), nil
}

func (s *Server) ChooseMyPracticePool(ctx context.Context, req api.ChooseMyPracticePoolRequestObject) (api.ChooseMyPracticePoolResponseObject, error) {
	accountID, _, err := s.viewer(ctx, "ChooseMyPracticePool")
	if err != nil {
		return nil, err
	}
	if err := s.studies.ChoosePracticePool(ctx, accountID, req.Body.FeaturedOnly); err != nil {
		return nil, s.fail("ChooseMyPracticePool", err)
	}
	return api.ChooseMyPracticePool204Response{}, nil
}
