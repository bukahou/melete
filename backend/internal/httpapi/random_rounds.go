package httpapi

import (
	"context"
	"errors"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/bank"
	"github.com/bukahou/melete/backend/internal/study"
)

// defaultRandomRounds 不指定时列几轮。
const defaultRandomRounds = 5

// ListMyRandomRounds 最近几轮随机。
func (s *Server) ListMyRandomRounds(ctx context.Context, req api.ListMyRandomRoundsRequestObject) (api.ListMyRandomRoundsResponseObject, error) {
	accountID, scope, err := s.viewer(ctx, "ListMyRandomRounds")
	if err != nil {
		return nil, err
	}
	slug, err := s.currentBank(ctx, accountID, scope, req.Params.Bank)
	if errors.Is(err, bank.ErrNotFound) {
		return api.ListMyRandomRounds404JSONResponse{NotFoundJSONResponse: notFound("题库不存在")}, nil
	}
	if err != nil {
		return nil, s.fail("ListMyRandomRounds.banks", err)
	}
	limit := defaultRandomRounds
	if req.Params.Limit != nil {
		limit = min(max(*req.Params.Limit, 1), 20)
	}
	rounds, err := s.studies.LoadRandomRounds(ctx, accountID, slug, deref(req.Params.PracticePool), limit)
	if err != nil {
		return nil, s.fail("ListMyRandomRounds", err)
	}
	out := make(api.ListMyRandomRounds200JSONResponse, 0, len(rounds))
	for _, r := range rounds {
		out = append(out, toAPIRandomRound(r))
	}
	return out, nil
}

func toAPIRandomRound(r study.RandomRound) api.RandomRound {
	drawn := api.DrillContext{Mode: api.DrillContextModeRandom, Seed: &r.Seed, Count: &r.Count}
	if r.FeaturedOnly {
		drawn.FeaturedOnly = new(true)
	}
	return api.RandomRound{
		Context: drawn,
		LastAt:  r.LastAt, Total: r.Total, Answered: r.Answered, Correct: r.Correct, Rate: r.Rate(),
	}
}
