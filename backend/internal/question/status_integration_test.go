package question

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/userid"
)

// 「每道题一格」与题目列表必须是同一批题、同一个顺序、同样的对错与收藏 —— 第 i 格点进去就是第 i 题。
func TestListStatusesMatchesList(t *testing.T) {
	db := openDueTestDB(t)
	ctx := context.Background()
	svc := NewService(NewMySQLRepository(db))
	bankID, q := entriesFixture(t, db)
	me, other := mkUser(t, db, "st-"+randSuffix()), mkUser(t, db, "st-o-"+randSuffix())
	tagA := mkTag(t, db, bankID, "A", q["s1#1"], q["s2#2"])
	tagB := mkTag(t, db, bankID, "B", q["s1#2"], q["s2#2"])

	attempt(t, db, me, q["s1#1"], 0)
	attempt(t, db, me, q["s1#1"], 1) // 先错后对 ⇒ 对
	attempt(t, db, me, q["s1#2"], 1)
	attempt(t, db, me, q["s1#2"], 0) // 先对后错 ⇒ 错
	attempt(t, db, other, q["s1#3"], 1)
	mustExec(t, db, `INSERT INTO bookmark (user_id,question_id,created_at) VALUES (?,?,UTC_TIMESTAMP()),(?,?,UTC_TIMESTAMP())`,
		me, q["s2#1"], other, q["s2#3"])

	s1, seed := "s1", int64(7)
	filters := map[string]ListFilter{
		"整个题库":    {},
		"一套卷子":    {Session: &s1},
		"题号段":     {NoFrom: 2, NoTo: 3},
		"标签交集":    {TagIDs: []int64{tagA, tagB}},
		"标签并集":    {AnyTagIDs: []int64{tagA, tagB}},
		"收藏":      {OnlyBookmarked: true},
		"有分歧":     {OnlyContested: true},
		"错题":      {Mode: "wrong"},
		"没做过":     {Mode: "unseen"},
		"错题 ∧ 标签": {Mode: "wrong", AnyTagIDs: []int64{tagB}},
		"打乱":      {Seed: &seed},
		"随机一轮":    {Seed: &seed, Take: 4},
	}
	for name, f := range filters {
		t.Run(name, func(t *testing.T) {
			f.AccountID = me
			set, err := svc.ListStatuses(ctx, bankID, f)
			if err != nil {
				t.Fatal(err)
			}
			f.Limit = 100
			page, err := svc.ListQuestions(ctx, bankID, f)
			if err != nil {
				t.Fatal(err)
			}
			want := make([]Status, len(page.Items))
			for i, it := range page.Items {
				want[i] = Status{ID: it.ID, ExternalNo: it.ExternalNo, LastCorrect: it.LastCorrect, Bookmarked: it.Bookmarked}
			}
			if !slices.EqualFunc(set.Items, want, sameStatus) {
				t.Fatalf("得到 %v\n期望（题目列表）%v", showStatuses(set.Items), showStatuses(want))
			}
			sum, err := svc.SummarizeSet(ctx, bankID, f)
			if err != nil || set.SetSummary != *sum {
				t.Fatalf("合计得到 %+v，小结是 %+v（%v）", set.SetSummary, sum, err)
			}
		})
	}

	// 阳性对照：上面比的是两个接口互相一致，这里钉住其中一个的实际内容
	set, err := svc.ListStatuses(ctx, bankID, ListFilter{AccountID: me})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := showStatuses(set.Items), []string{"1✓", "2✕", "3-", "1-★", "2-", "3-"}; !slices.Equal(got, want) {
		t.Fatalf("得到 %v，期望 %v", got, want)
	}
	if want := (SetSummary{Total: 6, Answered: 2, Correct: 1}); set.SetSummary != want {
		t.Fatalf("合计得到 %+v，期望 %+v", set.SetSummary, want)
	}

	if _, err := svc.ListStatuses(ctx, bankID, ListFilter{}); !errors.Is(err, ErrModeNeedsAccount) {
		t.Fatalf("没有账号应被拒，得到 %v", err)
	}
}

// 错题、不确定都只看最近一次，而且只看自己的。
func TestModesLookAtLatestAttempt(t *testing.T) {
	db := openDueTestDB(t)
	ctx := context.Background()
	svc := NewService(NewMySQLRepository(db))
	bankID, q := entriesFixture(t, db)
	me, other := mkUser(t, db, "md-"+randSuffix()), mkUser(t, db, "md-o-"+randSuffix())
	rated := func(who userid.UserID, qid int64, correct, rating any) {
		t.Helper()
		mustExec(t, db, `INSERT INTO attempt (user_id,question_id,chosen,correct,rating) VALUES (?,?,'A',?,?)`, who, qid, correct, rating)
	}
	rated(me, q["s1#1"], 0, 1) // 先错、后对 ⇒ 不算错；后来没评分 ⇒ 也不算不确定
	rated(me, q["s1#1"], 1, nil)
	rated(me, q["s1#2"], 1, 4) // 先对、后错，评了 2 ⇒ 都算
	rated(me, q["s1#2"], 0, 2)
	rated(me, q["s1#3"], 1, 1) // 答对了但没把握 ⇒ 只算不确定
	rated(other, q["s2#1"], 0, 1)

	for mode, want := range map[string][]int64{"wrong": {q["s1#2"]}, "unsure": {q["s1#2"], q["s1#3"]}} {
		page, err := svc.ListQuestions(ctx, bankID, ListFilter{AccountID: me, Mode: mode, Limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		got := []int64{}
		for _, it := range page.Items {
			got = append(got, it.ID)
		}
		if !slices.Equal(got, want) || page.Total != len(want) {
			t.Fatalf("%s：得到 %v（共 %d），期望 %v", mode, got, page.Total, want)
		}
	}
}

// 「最近一次」看时间，⛔ 不看 id：TiDB 的各节点各领一段自增 id，后写的那条 id 可能更小。
// 看错了的样子：刚做对的题还挂在错题里。
func TestLatestAttemptIsByTime(t *testing.T) {
	db := openDueTestDB(t)
	ctx := context.Background()
	svc := NewService(NewMySQLRepository(db))
	bankID, q := entriesFixture(t, db)
	me := mkUser(t, db, "lt-"+randSuffix())
	var top int64
	if err := db.Get(&top, `SELECT COALESCE(MAX(id), 0) + 10 FROM attempt`); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO attempt (id,user_id,question_id,chosen,correct,created_at) VALUES (?,?,?,'A',?,?)`
	mustExec(t, db, insert, top+1, me, q["s1#1"], 0, "2026-01-01 00:00:00") // id 大、写得早：错
	mustExec(t, db, insert, top, me, q["s1#1"], 1, "2026-01-02 00:00:00")   // id 小、写得晚：对

	set, err := svc.ListStatuses(ctx, bankID, ListFilter{AccountID: me, NoTo: 1, Session: ptr("s1")})
	if err != nil || showStatuses(set.Items)[0] != "1✓" {
		t.Fatalf("每道题一格：得到 %v，期望 1✓（%v）", showStatuses(set.Items), err)
	}
	page, err := svc.ListQuestions(ctx, bankID, ListFilter{AccountID: me, Session: ptr("s1"), Limit: 1})
	if err != nil || page.Items[0].LastCorrect == nil || !*page.Items[0].LastCorrect {
		t.Fatalf("题目列表的上次对错应是对，得到 %+v（%v）", page, err)
	}
	if wrong, err := svc.ListQuestions(ctx, bankID, ListFilter{AccountID: me, Mode: "wrong"}); err != nil || wrong.Total != 0 {
		t.Fatalf("已经做对了，不该还在错题里：得到 %d 题（%v）", wrong.Total, err)
	}
	if sum, err := svc.SummarizeSet(ctx, bankID, ListFilter{AccountID: me}); err != nil || sum.Correct != 1 {
		t.Fatalf("小结应算它答对，得到 %+v（%v）", sum, err)
	}
}

func ptr[T any](v T) *T { return &v }

func sameStatus(a, b Status) bool {
	return a.ID == b.ID && a.ExternalNo == b.ExternalNo && a.Bookmarked == b.Bookmarked &&
		(a.LastCorrect == nil) == (b.LastCorrect == nil) && (a.LastCorrect == nil || *a.LastCorrect == *b.LastCorrect)
}

// showStatuses：题号 + 上次对（✓）错（✕）没做过（-）+ 收藏（★）
func showStatuses(items []Status) []string {
	out := make([]string, len(items))
	for i, it := range items {
		mark := "-"
		if it.LastCorrect != nil && *it.LastCorrect {
			mark = "✓"
		} else if it.LastCorrect != nil {
			mark = "✕"
		}
		out[i] = string(rune('0'+it.ExternalNo)) + mark
		if it.Bookmarked {
			out[i] += "★"
		}
	}
	return out
}

// 题目详情里的术语：专门的在前，与考点同名的（分类的主条目）排在后面，最多 maxTerms 个。
func TestQuestionTerms(t *testing.T) {
	db := openDueTestDB(t)
	ctx := context.Background()
	repo := NewMySQLRepository(db)
	bankID, q := entriesFixture(t, db)
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE x FROM term_question x JOIN term t ON t.id=x.term_id WHERE t.bank_id=?`, bankID)
		_, _ = db.Exec(`DELETE FROM term WHERE bank_id=?`, bankID)
	})
	all := []int64{q["s1#1"], q["s1#2"], q["s1#3"], q["s2#1"]}
	mkTerm(t, db, bankID, "常见", `{"zh":"常见","ja":"よくある"}`, false, all[:3]...)
	mkTerm(t, db, bankID, "专门", `{"zh":"专门"}`, false, all[0])
	mkTerm(t, db, bankID, "次专门", `{"zh":"次专门"}`, false, all[:2]...)
	mkTerm(t, db, bankID, "主条目", `{"zh":"主条目"}`, true, all[0])
	mkTerm(t, db, bankID, "更常见的主条目", `{"zh":"更常见的主条目"}`, true, all[:2]...)
	mkTerm(t, db, bankID, "别的题的", `{"zh":"别的题的"}`, false, q["s2#2"])

	d, err := repo.FindQuestionByID(ctx, q["s1#1"], "ja")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, term := range d.Terms {
		got = append(got, term.Slug)
	}
	if want := []string{"专门", "次专门", "常见", "主条目"}; !slices.Equal(got, want) {
		t.Fatalf("得到 %v，期望 %v", got, want)
	}
	if d.Terms[2].Names["ja"] != "よくある" {
		t.Fatalf("名字没有带上：%+v", d.Terms[2])
	}
	if d, err := repo.FindQuestionByID(ctx, q["s2#3"], ""); err != nil || len(d.Terms) != 0 {
		t.Fatalf("没有术语的题应是空的，得到 %+v（%v）", d, err)
	}
}

func mkTerm(t *testing.T, db *sqlx.DB, bankID int64, slug, names string, lead bool, qids ...int64) {
	t.Helper()
	r, err := db.Exec(`INSERT INTO term (bank_id,slug,names,definition,category,is_lead) VALUES (?,?,?,'{}','x',?)`, bankID, slug, names, lead)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	for _, qid := range qids {
		mustExec(t, db, `INSERT INTO term_question (term_id,question_id) VALUES (?,?)`, id, qid)
	}
}
