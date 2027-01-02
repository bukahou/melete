package study

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bukahou/melete/backend/internal/currency"
	"github.com/bukahou/melete/backend/internal/userid"
)

// RandomRound 是一轮随机：同一个题库里同一个种子抽出来的那一批题。
//
// 一轮不是一次会话（见 Session）：歇了半天回来接着做的还是同一轮，紧接着换一批就是另一轮 —— 分轮只看种子，不看间隔。
type RandomRound struct {
	Seed  int64
	Count int // 抽几题（出处里记的）
	// FeaturedOnly 是不是从精选里抽的。同一个种子从全部里抽和从精选里抽是两批题
	FeaturedOnly bool
	LastAt       time.Time
	// Total 这一轮实际有几题：可抽的题比 Count 少时就是全部可抽的
	Total    int
	Answered int
	Correct  int
}

// Rate 是对的占做了的百分之几。有一轮就至少做过一题。
func (r RandomRound) Rate() int { return PercentRate(r.Correct, r.Answered) }

// randomAttemptLimit 往回看多少条随机作答。一轮通常几十题，够看最近二十来轮。
const randomAttemptLimit = 2000

// randomAttempt 是一条从「随机」做的作答。
type randomAttempt struct {
	QuestionID int64     `db:"question_id"`
	Correct    bool      `db:"correct"`
	Context    string    `db:"context"`
	CreatedAt  time.Time `db:"created_at"`
}

// LoadRandomRounds 取最近的几轮随机，从新到旧。后来停用的题不算：点进去那一轮里也没有它。
//
// withFeatured 为假时，从精选里抽的那几轮不列。调用方负责确认题库对这个账号可见。
func (s *service) LoadRandomRounds(ctx context.Context, accountID userid.UserID, slug string, withFeatured bool, limit int) ([]RandomRound, error) {
	var rows []randomAttempt
	err := s.db.SelectContext(ctx, &rows, `
		SELECT a.question_id, a.correct, a.context, a.created_at
		FROM attempt a
		JOIN question q ON q.id = a.question_id
		JOIN bank b     ON b.id = q.bank_id AND b.slug = ?
		WHERE a.user_id = ? AND `+currency.Counted("q")+` AND JSON_UNQUOTE(JSON_EXTRACT(a.context, '$.mode')) = 'random'
		ORDER BY a.created_at DESC, a.id DESC LIMIT ?`, slug, accountID, randomAttemptLimit)
	if err != nil {
		return nil, fmt.Errorf("查询随机作答: %w", err)
	}
	rounds := groupRandomRounds(rows, withFeatured, limit)
	if len(rounds) == 0 {
		return rounds, nil
	}
	pool, err := s.LoadPracticePool(ctx, accountID, slug)
	if err != nil {
		return nil, err
	}
	for i := range rounds {
		size := pool.Questions
		if rounds[i].FeaturedOnly {
			size = pool.Featured
		}
		rounds[i].Total = min(rounds[i].Count, size)
	}
	return rounds, nil
}

// groupRandomRounds 按种子归成一轮一轮。rows 从新到旧：一道题第一次出现的那条就是这一轮里最后一次作答，后面的不再数。
// 缺种子或题数的出处重建不出那一批题，跳过。
func groupRandomRounds(rows []randomAttempt, withFeatured bool, limit int) []RandomRound {
	type key struct {
		seed     int64
		count    int
		featured bool
	}
	type answer struct {
		round    int
		question int64
	}
	index := map[key]int{}
	counted := map[answer]bool{}
	out := []RandomRound{}
	for _, r := range rows {
		var c struct {
			Seed         *int64 `json:"seed"`
			Count        int    `json:"count"`
			FeaturedOnly bool   `json:"featuredOnly"`
		}
		if json.Unmarshal([]byte(r.Context), &c) != nil || c.Seed == nil || c.Count <= 0 {
			continue
		}
		if c.FeaturedOnly && !withFeatured {
			continue
		}
		k := key{*c.Seed, c.Count, c.FeaturedOnly}
		i, ok := index[k]
		if !ok {
			i = len(out)
			index[k] = i
			out = append(out, RandomRound{Seed: k.seed, Count: k.count, FeaturedOnly: k.featured, LastAt: r.CreatedAt})
		}
		a := answer{i, r.QuestionID}
		if counted[a] {
			continue
		}
		counted[a] = true
		out[i].Answered++
		if r.Correct {
			out[i].Correct++
		}
	}
	return out[:min(limit, len(out))]
}
