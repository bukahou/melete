package httpapi

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 考点页与考点总览：数与首页、题目列表一致，只算本人的，不认识的考点是 404。
func TestTopicsIntegration(t *testing.T) {
	db := openTestDB(t)
	stamp := time.Now().UnixNano() % 1e9
	exec := func(q string, args ...any) int64 {
		t.Helper()
		r, err := db.Exec(q, args...)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	newBank := func(name, visibility string, n int) (slug string, id int64, qs []int64) {
		slug = fmt.Sprintf("t-topics-%s-%d", name, stamp)
		id = exec(`INSERT INTO bank (slug, name, locale, kind, visibility, meta) VALUES (?, ?, 'zh', 'cert', ?, ?)`, slug, slug, visibility,
			`{"topicFamilies":[{"name":{"zh":"甲类","ja":"甲るい"},"topics":["甲","乙"]},{"name":{"zh":"丙类"},"topics":["丙"]}],
			  "topicSummaries":{"甲":{"zh":"甲是做什么的","ja":"甲とは"}},"topicCovers":{"甲":{"motif":"drum","hue":48,"seed":1}}}`)
		for i := range n {
			qs = append(qs, exec(`INSERT INTO question (bank_id, external_no, stem, kind, pick_count) VALUES (?, ?, '题干', 'single', 1)`, id, i+1))
		}
		return slug, id, qs
	}
	slug, bankID, qs := newBank("a", "public", 12)
	hidden, hiddenID, _ := newBank("h", "private", 1)
	tag := func(typ, value string, questions ...int64) int64 {
		id := exec(`INSERT INTO tag (bank_id, type, value) VALUES (?, ?, ?)`, bankID, typ, value)
		for _, q := range questions {
			exec(`INSERT INTO question_tag (question_id, tag_id) VALUES (?, ?)`, q, id)
		}
		return id
	}
	first, second, third := tag("topic", "甲", qs[0:6]...), tag("topic", "乙", qs[5:8]...), tag("topic", "丙", qs[8])
	empty, domain := tag("topic", "没有题"), tag("domain", "domain-1", qs...)
	for i, name := range []string{"考一次", "考两次", "别的分类"} {
		category := "甲"
		if i == 2 {
			category = "乙"
		}
		id := exec(`INSERT INTO term (bank_id, slug, names, definition, category) VALUES (?, ?, ?, '{}', ?)`, bankID, name, fmt.Sprintf(`{"zh":%q}`, name), category)
		for _, q := range qs[0 : i+1] {
			exec(`INSERT INTO term_question (term_id, question_id) VALUES (?, ?)`, id, q)
		}
	}
	newUser := func(name string) userid.UserID {
		raw, _ := userid.New()
		exec(`INSERT INTO users (id, username, status, created_at, updated_at) VALUES (?, ?, 1, UTC_TIMESTAMP(), UTC_TIMESTAMP())`, userid.UserID(raw), fmt.Sprintf("t-topics-%s-%d", name, stamp))
		return userid.UserID(raw)
	}
	me, someone := newUser("me"), newUser("other")
	t.Cleanup(func() {
		for _, id := range []userid.UserID{me, someone} {
			_, _ = db.Exec(`DELETE FROM attempt WHERE user_id = ?`, id)
			_, _ = db.Exec(`DELETE FROM users WHERE id = ?`, id)
		}
		for _, id := range []int64{bankID, hiddenID} {
			_, _ = db.Exec(`DELETE x FROM term_question x JOIN term t ON t.id = x.term_id WHERE t.bank_id = ?`, id)
			_, _ = db.Exec(`DELETE FROM term WHERE bank_id = ?`, id)
			_, _ = db.Exec(`DELETE x FROM question_tag x JOIN tag t ON t.id = x.tag_id WHERE t.bank_id = ?`, id)
			_, _ = db.Exec(`DELETE FROM tag WHERE bank_id = ?`, id)
			_, _ = db.Exec(`DELETE FROM question WHERE bank_id = ?`, id)
			_, _ = db.Exec(`DELETE FROM bank WHERE id = ?`, id)
		}
	})
	minute := 0
	attempt := func(who userid.UserID, q int64, correct bool, context string) {
		minute++
		exec(`INSERT INTO attempt (user_id, question_id, chosen, correct, context, created_at) VALUES (?, ?, 'A', ?, ?, ?)`,
			who, q, correct, context, time.Date(2026, 1, 1, 0, minute, 0, 0, time.UTC))
	}
	srv := newIntegrationServer(db)
	topic := func(who userid.UserID, id int64) *api.TopicPage {
		t.Helper()
		resp, err := srv.GetTopic(httplocale.WithLocale(contextAs(t, who), "zh"), api.GetTopicRequestObject{Slug: slug, TagId: id})
		if err != nil {
			t.Fatal(err)
		}
		if page, ok := resp.(api.GetTopic200JSONResponse); ok {
			p := api.TopicPage(page)
			return &p
		}
		return nil
	}
	next := func(p *api.TopicPage) string { return fmt.Sprintf("%s %d", p.Next.Kind, p.Next.Offset) }

	attempt(someone, qs[0], false, `{"mode":"random","seed":1,"count":10}`)
	p := topic(me, first)
	if p == nil || next(p) != "start 0" || p.Topic.SeenCount != 0 || p.LastAt != nil || *p.Topic.Marks != "------" {
		t.Fatalf("自己没做过，别人的 ⛔ 不算进来：得到 %+v", p)
	}
	if deref(p.Summary) != "甲是做什么的" || deref(p.GroupName) != "甲类" || p.SharePercent != 50 || p.Topic.Cover == nil {
		t.Fatalf("资料：得到 %+v", p)
	}
	if len(p.Siblings) != 1 || p.Siblings[0].Name != "乙" {
		t.Fatalf("同类的其他考点：得到 %+v", p.Siblings)
	}
	if p.TermCount != 2 || p.Terms[0].Name != "考两次" || p.Terms[0].QuestionCount != 2 || deref(p.TermCategory) != "甲" {
		t.Fatalf("术语：得到 %+v", p.Terms)
	}

	// 没有按考点练过：从第一道没做过的接着；旧写法的出处也认得，接在最近那道后面
	attempt(me, qs[0], true, `{"mode":"year","noFrom":1,"noTo":12}`)
	if p = topic(me, first); next(p) != "resume 1" {
		t.Fatalf("得到 %s", next(p))
	}
	attempt(me, qs[3], false, fmt.Sprintf(`{"mode":"tag","tagId":%d}`, first))
	if p = topic(me, first); next(p) != "resume 4" || *p.Topic.Marks != "y--x--" || p.Wrong.Count != 1 || p.Unseen.Count != 4 {
		t.Fatalf("得到 %s %s", next(p), *p.Topic.Marks)
	}
	// 走到最后一题了：回到第一道没做过的
	attempt(me, qs[5], true, fmt.Sprintf(`{"mode":"domain","tagIds":[%d]}`, first))
	if p = topic(me, first); next(p) != "resume 1" {
		t.Fatalf("得到 %s", next(p))
	}
	// ⭐ 各处的数是同一批题：按给出的出处去取，题数要对得上
	for _, set := range []api.TopicSet{p.Wrong, p.Unseen, {Count: p.Topic.QuestionCount, Context: p.Next.Context}} {
		d, ok := drillQueryFromContext(set.Context)
		if !ok {
			t.Fatalf("出处重建不出题目集合：%+v", set.Context)
		}
		got, err := srv.questions.ListStatuses(context.Background(), bankID, d.filter(me))
		if err != nil || got.Total != set.Count {
			t.Fatalf("%+v：页面写 %d 题，取到 %+v（%v）", set.Context, set.Count, got, err)
		}
	}
	for _, i := range []int{1, 2, 4} {
		attempt(me, qs[i], true, fmt.Sprintf(`{"mode":"pick","status":"unseen","tagIds":[%d]}`, first))
	}
	if p = topic(me, first); next(p) != "restart 0" || p.Topic.Standing == nil || *p.Topic.Standing != api.StandingLearning {
		t.Fatalf("全做过了：得到 %s %v", next(p), *p.Topic.Standing)
	}

	// 总览：一个考点一项，与考点页同一组数
	resp, err := srv.ListTopics(httplocale.WithLocale(contextAs(t, me), "zh"), api.ListTopicsRequestObject{Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	all := api.TopicCatalog(resp.(api.ListTopics200JSONResponse))
	var got string
	for _, g := range all.Groups {
		got += fmt.Sprintf("%s %s:", *g.SectionId, *g.Name)
		for _, c := range g.Topics {
			got += fmt.Sprintf(" %s %d/%d", c.Name, c.SeenCount, c.QuestionCount)
			if page := topic(me, c.TagIds[0]); page.Topic.SeenCount != c.SeenCount || page.Topic.WrongCount != c.WrongCount {
				t.Errorf("%s：总览与考点页的数不一样", c.Name)
			}
		}
		got += "；"
	}
	if want := "s1 甲类: 甲 6/6 乙 1/3；s2 丙类: 丙 0/1；"; got != want {
		t.Fatalf("总览：得到 %s\n期望 %s", got, want)
	}
	if all.Counts != (api.TopicCounts{All: 3, Unseen: 1}) {
		t.Fatalf("各状态的个数：得到 %+v", all.Counts)
	}

	// 考点表里的封面与别处是同一张；考纲域没有封面
	for typ, want := range map[api.GetMyTagStatsParamsType]string{"topic": "甲 drum", "domain": "domain-1 "} {
		r, err := srv.GetMyTagStats(contextAs(t, me), api.GetMyTagStatsRequestObject{Params: api.GetMyTagStatsParams{Bank: &slug, Type: typ}})
		if err != nil {
			t.Fatal(err)
		}
		rows := r.(api.GetMyTagStats200JSONResponse)
		if got := rows[0].Value + " " + deref(rows[0].Cover).Motif; got != want {
			t.Errorf("%s：得到 %q，期望 %q", typ, got, want)
		}
	}

	for name, id := range map[string]int64{"没有题的考点": empty, "考纲域": domain, "不存在的": 1 << 60} {
		if topic(me, id) != nil {
			t.Errorf("%s：应是 404", name)
		}
	}
	if topic(me, second) == nil || topic(me, third) == nil {
		t.Error("有题的考点应该打得开")
	}
	if r, err := srv.GetTopic(contextAs(t, me), api.GetTopicRequestObject{Slug: hidden, TagId: first}); err != nil {
		t.Fatal(err)
	} else if _, ok := r.(api.GetTopic404JSONResponse); !ok {
		t.Errorf("看不到的题库：得到 %T", r)
	}
	if r, err := srv.ListTopics(contextAs(t, me), api.ListTopicsRequestObject{Slug: hidden}); err != nil {
		t.Fatal(err)
	} else if _, ok := r.(api.ListTopics404JSONResponse); !ok {
		t.Errorf("看不到的题库：得到 %T", r)
	}
}
