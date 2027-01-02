package study

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/question"
)

// 最近几轮随机：同一个种子是一轮，中间隔多久都算；换了种子就是另一轮，哪怕接得很紧。别的题库、别的入口、别人的不算。
func TestRandomRoundsIntegration(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	svc := NewService(db, question.NewMySQLRepository(db))
	b := mapFixture(t, db, 4, `{}`)
	other := mapFixture(t, db, 2, `{}`)
	me := mkUser(t, db, fmt.Sprintf("rr-%d", time.Now().UnixNano()%1e9))
	stranger := mkUser(t, db, fmt.Sprintf("rr-o-%d", time.Now().UnixNano()%1e9))

	do := func(who any, q int64, correct int, context, at string) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO attempt (user_id,question_id,chosen,correct,context,created_at) VALUES (?,?,'A',?,?,?)`, who, q, correct, context, at); err != nil {
			t.Fatal(err)
		}
	}
	round := func(seed, count int) string {
		return fmt.Sprintf(`{"mode":"random","seed":%d,"count":%d}`, seed, count)
	}
	if got, err := svc.LoadRandomRounds(ctx, me, b.slug, true, 5); err != nil || len(got) != 0 {
		t.Fatalf("没做过随机应为空，得到 %+v（%v）", got, err)
	}
	// 第一轮：做了 2 题，歇了一天又回来，把第 1 题改对
	do(me, b.qs[0], 0, round(7, 3), "2026-01-01 10:00:00")
	do(me, b.qs[1], 0, round(7, 3), "2026-01-01 10:01:00")
	do(me, b.qs[0], 1, round(7, 3), "2026-01-02 10:00:00")
	// 第二轮：第一轮歇着的时候开的，只隔一分钟，抽的题数比题库还多
	do(me, b.qs[1], 1, round(8, 10), "2026-01-01 10:02:00")
	// 都不算
	do(me, b.qs[1], 1, `{"mode":"year","session":"","noFrom":1,"noTo":4}`, "2026-01-03 10:00:00")
	do(me, b.qs[1], 1, `{"mode":"random"}`, "2026-01-03 10:01:00")
	do(me, other.qs[0], 1, round(9, 2), "2026-01-03 10:02:00")
	do(stranger, b.qs[0], 1, round(10, 2), "2026-01-03 10:03:00")

	got, err := svc.LoadRandomRounds(ctx, me, b.slug, true, 5)
	if err != nil {
		t.Fatal(err)
	}
	show := func(rs []RandomRound) string {
		out := ""
		for _, r := range rs {
			out += fmt.Sprintf("[种子 %d %s 共 %d 做 %d 对 %d %d%%]", r.Seed, r.LastAt.Format("01-02 15:04"), r.Total, r.Answered, r.Correct, r.Rate())
		}
		return out
	}
	want := "[种子 7 01-02 10:00 共 3 做 2 对 1 50%][种子 8 01-01 10:02 共 4 做 1 对 1 100%]"
	if show(got) != want {
		t.Fatalf("得到 %s\n期望 %s", show(got), want)
	}
	if got, err := svc.LoadRandomRounds(ctx, me, b.slug, true, 1); err != nil || len(got) != 1 || got[0].Seed != 7 {
		t.Fatalf("只要一轮时应是最近的那轮，得到 %s（%v）", show(got), err)
	}
}

// 标签统计：一道没做过的只在明说要时才列，排在最后；题数、还错几题对得上。
func TestTagStatsWithUnseenTags(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	svc := NewService(db, question.NewMySQLRepository(db))
	b := mapFixture(t, db, 6, `{}`)
	me := mkUser(t, db, fmt.Sprintf("ts-%d", time.Now().UnixNano()%1e9))
	tagQuestions(t, db, b.bankID, "topic", "拿稳了", "", b.qs[0], b.qs[1])
	tagQuestions(t, db, b.bankID, "topic", "一没做过，题少", "", b.qs[5])
	tagQuestions(t, db, b.bankID, "topic", "没做过，题多", "", b.qs[4], b.qs[5])
	tagQuestions(t, db, b.bankID, "topic", "常错", "", b.qs[1], b.qs[2], b.qs[3], b.qs[4])
	for i, chosen := range []string{"A", "A", "B"} { // 参考答案都是 A
		mustRecord(t, ctx, svc, me, b.qs[i], chosen)
	}
	show := func(minAttempts int) string {
		t.Helper()
		rows, err := svc.LoadTagStats(ctx, me, b.slug, "topic", minAttempts)
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, r := range rows {
			out += fmt.Sprintf("[%s %d/%d 对 %d 错 %d]", r.Value, r.Total, r.Questions, r.Correct, r.Wrong)
		}
		return out
	}
	seen := "[常错 2/4 对 1 错 1][拿稳了 2/2 对 2 错 0]"
	if got := show(1); got != seen {
		t.Fatalf("至少做过一题的：得到 %s，期望 %s", got, seen)
	}
	if got, want := show(0), seen+"[没做过，题多 0/2 对 0 错 0][一没做过，题少 0/1 对 0 错 0]"; got != want {
		t.Fatalf("连没做过的：得到 %s\n期望 %s", got, want)
	}
}
