// Package expectedscore 估计「现在从整个题库随机抽题，能答对百分之几」。
//
// 一道题现在答不答得对，主要看两件事：上一次答对没有、隔了多久没碰。
// 所以按「上次对错 × 间隔」分成几格，每格的答对率用本人近期的重做来统计（间隔表），
// 再把题库里每道题落到各自那一格取平均。没做过的题用本人第一次做题的正确率代替。
//
// 它与按次数算的正确率、按「每题最近一次」算的掌握率是不同的口径：
// 前者混进了很久以前的水平，后者把刚做对的题当成一直会，两个都答不了「现在去考能对多少」。
//
// 纯函数，不碰数据库；取作答记录是 study 包的事。
package expectedscore

import (
	"math"
	"time"
)

const (
	// DefaultMinSeen 是题库没写一场考试的题数时，给出估计前至少要做过的题数（去重）。
	DefaultMinSeen = 20
	// ChangeDays 是「比多少天前」的天数：用同一套算法再估一次那一刻，与现在相减。
	ChangeDays = 14

	// retryWindow 是间隔表只看多久以内的重做：更早的重做反映的是当时的水平。
	retryWindow = 14 * 24 * time.Hour
	// minRetryGap 是重做算进间隔表的最短间隔。刚看过答案马上再做，对了也不说明记住了。
	minRetryGap = 12 * time.Hour
	// priorWeight 是默认值折合成多少次作答：本人在某一格里的次数越多，默认值的分量越轻。
	priorWeight = 10
	// firstTryPrior 是「第一次做就答对」的默认正确率。
	firstTryPrior = 0.35
)

// bandLimits 是间隔分档的上界（不含），最后一档没有上界。
var bandLimits = [...]time.Duration{36 * time.Hour, 84 * time.Hour, 180 * time.Hour}

const bandCount = len(bandLimits) + 1

// retryPrior 是间隔表的默认值：[上次对错][间隔档]，本人重做次数还少时靠它撑着。
//
// 来历：用同一套规则在一个作答量足够大的账号上统计得出，目前只有这一份依据。
// 有更多账号攒够重做之后，应当用它们合起来重新统计。
var retryPrior = [2][bandCount]float64{
	wrong: {0.56, 0.51, 0.45, 0.37},
	right: {0.74, 0.74, 0.71, 0.55},
}

// 间隔表的行：上一次作答的对错。
const (
	wrong = 0
	right = 1
)

// Attempt 是一次作答里估计要用到的三样。
type Attempt struct {
	QuestionID int64
	Correct    bool
	At         time.Time
}

// Estimate 是估计结果。
type Estimate struct {
	Rate      *int    // 0–100，四舍五入；nil = 做过的题还不够，不给数
	Remaining int     // 还要再做几道（去重）才给数；0 表示已给出
	Change    *Change // nil = 现在没有数，或 ChangeDays 天前还给不出数
}

// Change 是与 Days 天前相比的变化，单位是百分点，可正可负。
type Change struct {
	Days   int
	Points int
}

// EstimateScore 由一个账号在一个题库的全部作答，估计 now 那一刻的预计正确率。
//
// attempts 按作答先后排列；questionCount 是题库总题数；
// examQuestions 是一场正式考试的题数，做过的题不满这个数之前不给数，≤ 0 表示题库没写。
func EstimateScore(attempts []Attempt, questionCount, examQuestions int, now time.Time) Estimate {
	minSeen := examQuestions
	if minSeen <= 0 {
		minSeen = DefaultMinSeen
	}
	current := snapshotAt(attempts, now)
	if current.seen() < minSeen {
		return Estimate{Remaining: minSeen - current.seen()}
	}
	rate := current.rate(questionCount)
	estimate := Estimate{Rate: &rate}
	if before := snapshotAt(attempts, now.AddDate(0, 0, -ChangeDays)); before.seen() >= minSeen {
		estimate.Change = &Change{Days: ChangeDays, Points: rate - before.rate(questionCount)}
	}
	return estimate
}

// tally 是一组作答的次数与其中答对的次数。
type tally struct{ total, correct int }

func (t *tally) add(correct bool) {
	t.total++
	if correct {
		t.correct++
	}
}

// smoothedRate 是掺了默认值的正确率：次数为 0 时就是默认值，次数越多越接近实际。
func (t tally) smoothedRate(prior float64) float64 {
	return (float64(t.correct) + priorWeight*prior) / (float64(t.total) + priorWeight)
}

// snapshot 是某一时刻的状况，只含那一刻之前的作答。
type snapshot struct {
	firstTries tally               // 每道题第一次作答
	retries    [2][bandCount]tally // 间隔表的原始计数：近期重做，按 [上次对错][间隔档]
	questions  [2][bandCount]int   // 做过的题现在落在哪一格：[最近一次对错][距今档]
}

func snapshotAt(attempts []Attempt, at time.Time) snapshot {
	var s snapshot
	latest := make(map[int64]Attempt)
	for _, a := range attempts {
		if a.At.After(at) {
			continue
		}
		previous, retried := latest[a.QuestionID]
		latest[a.QuestionID] = a
		if !retried {
			s.firstTries.add(a.Correct)
			continue
		}
		gap := a.At.Sub(previous.At)
		if gap >= minRetryGap && at.Sub(a.At) <= retryWindow {
			s.retries[rowOf(previous.Correct)][bandOf(gap)].add(a.Correct)
		}
	}
	for _, a := range latest {
		s.questions[rowOf(a.Correct)][bandOf(at.Sub(a.At))]++
	}
	return s
}

// seen 是做过的不同题数：每道做过的题恰好有一次首做。
func (s snapshot) seen() int { return s.firstTries.total }

// rate 是整个题库的预计正确率（0–100，四舍五入）。只在做过至少一道题时调用。
func (s snapshot) rate(questionCount int) int {
	unseen := max(questionCount-s.seen(), 0)
	expected := float64(unseen) * s.firstTries.smoothedRate(firstTryPrior)
	for row := range s.questions {
		for band, count := range s.questions[row] {
			expected += float64(count) * s.retries[row][band].smoothedRate(retryPrior[row][band])
		}
	}
	return int(math.Round(100 * expected / float64(s.seen()+unseen)))
}

func rowOf(correct bool) int {
	if correct {
		return right
	}
	return wrong
}

func bandOf(gap time.Duration) int {
	for band, limit := range bandLimits {
		if gap < limit {
			return band
		}
	}
	return len(bandLimits)
}
