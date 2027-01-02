package study

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/topicmap"
)

// 知识地图从库里取出来的数，与点进去练的时候取到的题必须是同一批。
func TestTopicMapIntegration(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	repo := question.NewMySQLRepository(db)
	svc, questions := NewService(db, repo), question.NewService(repo)

	// 200 题 ⇒ 一格至少 3 题
	b := mapFixture(t, db, 200, `{
		"topicFamilies": [{"name": {"zh": "甲类", "ja": "甲"}, "topics": ["大", "碎一", "碎二"]}],
		"topicShortNames": {"大": "D"}
	}`)
	// 题号倒过来：点阵的次序照题号，⛔ 不是照入库的先后
	if _, err := db.Exec(`UPDATE question SET external_no = 1000 - external_no WHERE bank_id = ?`, b.bankID); err != nil {
		t.Fatal(err)
	}
	other := mapFixture(t, db, 3, `{}`)
	tagged := func(typ, value, i18n string, qs ...int64) int64 {
		t.Helper()
		return tagQuestions(t, db, b.bankID, typ, value, i18n, qs...)
	}
	big := tagged("topic", "大", "", b.qs[0:20]...)
	tagged("topic", "碎一", "", b.qs[19], b.qs[20]) // b.qs[19] 同时挂着「大」
	tagged("topic", "碎二", "", b.qs[20], b.qs[21]) // b.qs[20] 同时挂着「碎一」
	tagged("domain", "domain-1", `{"zh":"第一域"}`, b.qs...)
	tagged("concept", "概念", "", b.qs...) // ⛔ 原理标签不上地图

	me, someone := mkUser(t, db, fmt.Sprintf("map-%d", time.Now().UnixNano()%1e9)), mkUser(t, db, fmt.Sprintf("map-o-%d", time.Now().UnixNano()%1e9))
	// 先错后对的算对；别人的作答与别的题库的作答 ⛔ 不能算进来
	for _, a := range []struct {
		q      int64
		chosen string
	}{{b.qs[0], "B"}, {b.qs[0], "A"}, {b.qs[1], "B"}, {b.qs[20], "B"}, {other.qs[0], "B"}} {
		mustRecordAs(t, ctx, svc, me, a.q, a.chosen)
	}
	mustRecordAs(t, ctx, svc, someone, b.qs[2], "B")

	m, err := svc.LoadTopicMap(ctx, me, b.slug)
	if err != nil {
		t.Fatal(err)
	}
	if m.BankSlug != b.slug || len(m.Groups) != 1 || m.Groups[0].Label.Names["ja"] != "甲" || len(m.Groups[0].Cells) != 2 {
		t.Fatalf("应只有「甲类」一组两格，得到 %+v", m)
	}
	cells := m.Groups[0].Cells
	if c := cells[0]; c.Tags[0].ID != big || c.ShortName != "D" || c.Tally != (topicmap.Tally{Questions: 20, Seen: 2, Correct: 1}) {
		t.Fatalf("「大」：得到 %+v", c)
	}
	if c := cells[1]; !c.Merged || len(c.Tags) != 2 || c.Tally != (topicmap.Tally{Questions: 3, Seen: 1, Correct: 0}) {
		t.Fatalf("「碎一」「碎二」并成的一格：得到 %+v", c)
	}
	// ⭐ 每一格写的数 = 拿它的标签去取题得到的数
	for _, c := range cells {
		ids := make([]int64, len(c.Tags))
		for i, tag := range c.Tags {
			ids[i] = tag.ID
		}
		sum, err := questions.SummarizeSet(ctx, b.bankID, question.ListFilter{AccountID: me, AnyTagIDs: ids})
		if err != nil {
			t.Fatal(err)
		}
		if got := (topicmap.Tally{Questions: sum.Total, Seen: sum.Answered, Correct: sum.Correct}); got != c.Tally {
			t.Fatalf("标签 %v：点进去是 %+v，地图上写 %+v", ids, got, c.Tally)
		}
		// 点阵里第几个点，就是题目列表里的第几题
		set, err := questions.ListStatuses(ctx, b.bankID, question.ListFilter{AccountID: me, AnyTagIDs: ids})
		if err != nil {
			t.Fatal(err)
		}
		var marks strings.Builder
		for _, it := range set.Items {
			switch {
			case it.LastCorrect == nil:
				marks.WriteByte('-')
			case *it.LastCorrect:
				marks.WriteByte('y')
			default:
				marks.WriteByte('x')
			}
		}
		if marks.String() != c.Marks {
			t.Fatalf("标签 %v：题目列表是 %s，点阵是 %s", ids, marks.String(), c.Marks)
		}
	}
	if len(m.Domains) != 1 || m.Domains[0].Tag.Names["zh"] != "第一域" || m.Domains[0].Questions != 200 || m.Domains[0].Seen != 3 {
		t.Fatalf("考纲域：得到 %+v", m.Domains)
	}
	if m.Basis != topicmap.BasisSize || len(m.Weakest) != 1 || m.Weakest[0].Tags[0].ID != big {
		t.Fatalf("才做了 3 题，应给题最多的：得到 %s %+v", m.Basis, m.Weakest)
	}

	if _, err := svc.LoadTopicMap(ctx, me, "no-such-bank"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("题库不存在应返回 ErrNotFound，得到 %v", err)
	}
}

// 没有大类、有考纲树的题库：按树的考纲域分，名字取考纲域标签的。
func TestTopicMapUsesTreeDomains(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	svc := NewService(db, question.NewMySQLRepository(db))
	b := mapFixture(t, db, 6, `{"topicFamilies": null, "topicTree": [
		{"domain": "domain-1", "groups": [{"name": "一", "topics": ["a"]}, {"name": "二", "topics": ["b"]}]},
		{"domain": "domain-2", "groups": [{"name": "三", "topics": ["c", "考纲里有、题库里没有"]}]}
	]}`)
	tagQuestions(t, db, b.bankID, "domain", "domain-1", `{"ja":"一の分野"}`, b.qs[0:4]...)
	tagQuestions(t, db, b.bankID, "domain", "domain-2", `{"ja":"二の分野"}`, b.qs[4:6]...)
	tagQuestions(t, db, b.bankID, "topic", "a", "", b.qs[0:3]...)
	tagQuestions(t, db, b.bankID, "topic", "b", "", b.qs[3])
	tagQuestions(t, db, b.bankID, "topic", "c", "", b.qs[4:6]...)

	m, err := svc.LoadTopicMap(ctx, mkUser(t, db, fmt.Sprintf("tree-%d", time.Now().UnixNano()%1e9)), b.slug)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Groups) != 2 || m.Groups[0].Label.Names["ja"] != "一の分野" || len(m.Groups[0].Cells) != 2 ||
		m.Groups[1].Label.Names["ja"] != "二の分野" || len(m.Groups[1].Cells) != 1 {
		t.Fatalf("应按两个考纲域分：得到 %+v", m.Groups)
	}
}

// 各项计数、标签统计与知识地图的「最近一次」都看时间，⛔ 不看 id（id 大不等于写得晚，见 question.LatestAttempts）。
func TestStudyStatsUseLatestByTime(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	svc := NewService(db, question.NewMySQLRepository(db))
	b := mapFixture(t, db, 2, `{}`)
	tagQuestions(t, db, b.bankID, "topic", "a", "", b.qs...)
	me := mkUser(t, db, fmt.Sprintf("late-%d", time.Now().UnixNano()%1e9))
	var top int64
	if err := db.Get(&top, `SELECT COALESCE(MAX(id), 0) + 10 FROM attempt`); err != nil {
		t.Fatal(err)
	}
	for _, a := range []struct {
		id      int64
		correct int
		at      string
	}{{top + 1, 0, "2026-01-01 00:00:00"}, {top, 1, "2026-01-02 00:00:00"}} {
		if _, err := db.Exec(`INSERT INTO attempt (id,user_id,question_id,chosen,correct,created_at) VALUES (?,?,?,'A',?,?)`, a.id, me, b.qs[0], a.correct, a.at); err != nil {
			t.Fatal(err)
		}
	}
	if p, err := svc.LoadProgress(ctx, me, b.slug); err != nil || p.CorrectCount != 1 || p.WrongCount != 0 {
		t.Fatalf("进度：应是对 1 错 0，得到 %+v（%v）", p, err)
	}
	if s, err := svc.LoadTagStats(ctx, me, b.slug, "topic", 1); err != nil || len(s) != 1 || s[0].Correct != 1 {
		t.Fatalf("标签统计：得到 %+v（%v）", s, err)
	}
	if m, err := svc.LoadTopicMap(ctx, me, b.slug); err != nil || m.Groups[0].Cells[0].Wrong() != 0 {
		t.Fatalf("知识地图：得到 %+v（%v）", m, err)
	}
}

// mapFixture 建一个带 meta 的题库和 n 道题（参考答案是 A），不带任何标签。⛔ 只删自己造的行。
func mapFixture(t *testing.T, db *sqlx.DB, n int, meta string) gradeBank {
	t.Helper()
	exec := func(query string, args ...any) int64 {
		t.Helper()
		r, err := db.Exec(query, args...)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	slug := fmt.Sprintf("map-%d", time.Now().UnixNano()%1e9)
	b := gradeBank{slug: slug, bankID: exec(`INSERT INTO bank (slug,name,locale,kind,meta) VALUES (?,?,'zh','custom',?)`, slug, slug, meta)}
	t.Cleanup(func() {
		for _, stmt := range []string{
			`DELETE x FROM question_tag x JOIN question q ON q.id=x.question_id WHERE q.bank_id=?`,
			`DELETE FROM tag WHERE bank_id=?`,
			`DELETE x FROM card x JOIN question q ON q.id=x.question_id WHERE q.bank_id=?`,
			`DELETE x FROM attempt x JOIN question q ON q.id=x.question_id WHERE q.bank_id=?`,
			`DELETE x FROM answer_claim x JOIN question q ON q.id=x.question_id WHERE q.bank_id=?`,
			`DELETE FROM question WHERE bank_id=?`,
			`DELETE FROM bank WHERE id=?`,
		} {
			_, _ = db.Exec(stmt, b.bankID)
		}
	})
	for i := 1; i <= n; i++ {
		b.qs = append(b.qs, exec(`INSERT INTO question (bank_id,external_no,stem,kind,pick_count) VALUES (?,?,'题面','single',1)`, b.bankID, i))
	}
	exec(`INSERT INTO answer_claim (question_id,source,answer) SELECT id,'ai_verdict','A' FROM question WHERE bank_id=?`, b.bankID)
	return b
}

// tagQuestions 在题库下建一个标签，挂到给定的题上。i18n 为空表示没有多语言的名字。
func tagQuestions(t *testing.T, db *sqlx.DB, bankID int64, typ, value, i18n string, qs ...int64) int64 {
	t.Helper()
	var names any
	if i18n != "" {
		names = i18n
	}
	r, err := db.Exec(`INSERT INTO tag (bank_id, type, value, i18n) VALUES (?,?,?,?)`, bankID, typ, value, names)
	if err != nil {
		t.Fatalf("建标签 %s: %v", value, err)
	}
	id, _ := r.LastInsertId()
	for _, q := range qs {
		if _, err := db.Exec(`INSERT INTO question_tag (question_id, tag_id) VALUES (?,?)`, q, id); err != nil {
			t.Fatal(err)
		}
	}
	return id
}
