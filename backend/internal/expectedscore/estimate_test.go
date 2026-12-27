package expectedscore

import (
	"fmt"
	"testing"
	"time"
)

var now = time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

// did 是「ago 之前做了 question 这道题」。
func did(question int64, correct bool, ago time.Duration) Attempt {
	return Attempt{QuestionID: question, Correct: correct, At: now.Add(-ago)}
}

// firstTries 造 n 道题、每道做过一次的历史。
func firstTries(n int, correct bool, ago time.Duration) []Attempt {
	history := make([]Attempt, 0, n)
	for q := 1; q <= n; q++ {
		history = append(history, did(int64(q), correct, ago))
	}
	return history
}

func checkRate(t *testing.T, got Estimate, want int) {
	t.Helper()
	if got.Rate == nil {
		t.Fatalf("应给出 %d，却没有给数（还差 %d 道）", want, got.Remaining)
	}
	if *got.Rate != want || got.Remaining != 0 {
		t.Fatalf("得到 %d（还差 %d 道），期望 %d（还差 0 道）", *got.Rate, got.Remaining, want)
	}
}

func checkWaiting(t *testing.T, got Estimate, remaining int) {
	t.Helper()
	if got.Rate != nil || got.Change != nil {
		t.Fatalf("题数不够时不应给数：%+v", got)
	}
	if got.Remaining != remaining {
		t.Fatalf("还差 %d 道，期望 %d", got.Remaining, remaining)
	}
}

func TestWaitsForOneExamOfDistinctQuestions(t *testing.T) {
	checkWaiting(t, EstimateScore(nil, 100, 3, now), 3)
	checkWaiting(t, EstimateScore(nil, 0, 3, now), 3)

	// 同一道题做两次只算一道
	history := []Attempt{did(1, true, 3*time.Hour), did(2, true, 2*time.Hour), did(1, true, time.Hour)}
	checkWaiting(t, EstimateScore(history, 3, 3, now), 1)

	checkRate(t, EstimateScore(append(history, did(3, true, 0)), 3, 3, now), 74)
}

func TestWaitsForDefaultCountWhenBankHasNoExamSize(t *testing.T) {
	checkWaiting(t, EstimateScore(firstTries(DefaultMinSeen-1, true, 0), DefaultMinSeen, 0, now), 1)
	checkRate(t, EstimateScore(firstTries(DefaultMinSeen, true, 0), DefaultMinSeen, 0, now), 74)
}

// 只做过一次、没有任何重做：用的全是默认值，正好能逐档看到界线落在哪一边。
func TestIntervalBands(t *testing.T) {
	cases := []struct {
		ago            time.Duration
		correct, wrong int
	}{
		{0, 74, 56},
		{36*time.Hour - time.Second, 74, 56},
		{36 * time.Hour, 74, 51},
		{84*time.Hour - time.Second, 74, 51},
		{84 * time.Hour, 71, 45},
		{180*time.Hour - time.Second, 71, 45},
		{180 * time.Hour, 55, 37},
		{300 * day, 55, 37},
	}
	for _, c := range cases {
		t.Run(fmt.Sprint(c.ago), func(t *testing.T) {
			checkRate(t, EstimateScore([]Attempt{did(1, true, c.ago)}, 1, 1, now), c.correct)
			checkRate(t, EstimateScore([]Attempt{did(1, false, c.ago)}, 1, 1, now), c.wrong)
		})
	}
}

func TestOnlyLatestAttemptDecides(t *testing.T) {
	// 间隔不到 12 小时的重做不进间隔表，所以这里仍是默认值
	history := []Attempt{did(1, false, 2*time.Hour), did(1, true, time.Hour)}
	checkRate(t, EstimateScore(history, 1, 1, now), 74)
	history = []Attempt{did(1, true, 2*time.Hour), did(1, false, time.Hour)}
	checkRate(t, EstimateScore(history, 1, 1, now), 56)
}

func TestUnseenQuestionsUseFirstTryAccuracy(t *testing.T) {
	// 首做 1 次对 1 次 ⇒ (1 + 10×0.35) / 11 = 0.4091；(0.74 + 3×0.4091) / 4 = 49.2%
	checkRate(t, EstimateScore([]Attempt{did(1, true, 0)}, 4, 1, now), 49)
	// 首做错、重做对：首做正确率只看第一次 ⇒ 3.5 / 11 = 0.3182；(0.74 + 3×0.3182) / 4 = 42.4%
	history := []Attempt{did(1, false, time.Hour), did(1, true, 0)}
	checkRate(t, EstimateScore(history, 4, 1, now), 42)
}

// 第 1 题的重做进不进间隔表，由第 2 题（上次做错、同一间隔档）的预计值看出来。
func TestOwnRetriesAdjustTheTable(t *testing.T) {
	// 进表：上次错、第一档 ⇒ (1 + 5.6) / 11 = 0.60；(0.74 + 0.60) / 2 = 67。不进表：(0.74 + 0.56) / 2 = 65
	probe := did(2, false, 0)
	checkRate(t, EstimateScore([]Attempt{did(1, false, 12*time.Hour), did(1, true, 0), probe}, 2, 1, now), 67)
	checkRate(t, EstimateScore([]Attempt{did(1, false, 12*time.Hour-time.Second), did(1, true, 0), probe}, 2, 1, now), 65)
	// 重做又错：(0 + 5.6) / 11 = 0.509；两道都是上次错 ⇒ 51
	checkRate(t, EstimateScore([]Attempt{did(1, false, 12*time.Hour), did(1, false, 0), probe}, 2, 1, now), 51)
}

func TestOnlyRecentRetriesCount(t *testing.T) {
	// 重做发生在两周前、与上一次隔 48 小时（第二档）；第 2 题上次错、隔 48 小时，读的是同一格。
	retryAt := func(ago time.Duration) []Attempt {
		return []Attempt{did(1, false, ago+2*day), did(1, true, ago), did(2, false, 2*day)}
	}
	// 在窗口内：(1 + 5.1) / 11 = 0.5545；(0.55 + 0.5545) / 2 = 55。窗口外：(0.55 + 0.51) / 2 = 53
	checkRate(t, EstimateScore(retryAt(14*day), 2, 2, now), 55)
	checkRate(t, EstimateScore(retryAt(14*day+time.Second), 2, 2, now), 53)
}

func TestIgnoresAttemptsAfterNow(t *testing.T) {
	checkWaiting(t, EstimateScore([]Attempt{did(1, true, -time.Second)}, 1, 1, now), 1)
}

func TestChangeSinceTwoWeeksAgo(t *testing.T) {
	// 两周前那一刻刚做对（74），之后没再碰，今天已经是最远的一档（55）
	got := EstimateScore([]Attempt{did(1, true, 14*day)}, 1, 1, now)
	checkRate(t, got, 55)
	if got.Change == nil || *got.Change != (Change{Days: 14, Points: -19}) {
		t.Fatalf("两周变化应为 14 天 −19，得到 %+v", got.Change)
	}

	// 两周前做错（56），今天做对（74）
	got = EstimateScore([]Attempt{did(1, false, 14*day), did(1, true, 0)}, 1, 1, now)
	checkRate(t, got, 74)
	if got.Change == nil || got.Change.Points != 18 {
		t.Fatalf("两周变化应为 +18，得到 %+v", got.Change)
	}
}

func TestNoChangeWhenTwoWeeksAgoWasNotEnough(t *testing.T) {
	// 两周前只做过 1 道，不满 2 道 ⇒ 现在有数，变化缺省
	got := EstimateScore([]Attempt{did(1, true, 14*day), did(2, true, 14*day-time.Second)}, 2, 2, now)
	checkRate(t, got, 55)
	if got.Change != nil {
		t.Fatalf("两周前题数不够，不应有变化，得到 %+v", got.Change)
	}
}
