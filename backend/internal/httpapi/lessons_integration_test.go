package httpapi

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/study"
)

// featuredNos 是挑作精选的题。考点「甲」管 1–4 题，里面精选 1、2；「乙」管 3 和 5–12，里面精选 5、8。
var featuredNos = []int{1, 2, 5, 8}

// giveLessons 给题库切成五课：搬 1–4、装 5–7、存 8、摆 9–12（没有精选）、空（没有题）。第 3 题另外沾着「存」。
func (b *currencyBank) giveLessons(t *testing.T, db *sqlx.DB) {
	t.Helper()
	exec := func(q string, args ...any) int64 {
		t.Helper()
		r, err := db.Exec(q, args...)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	exec(`INSERT INTO lesson_task (bank_id, code, domain, name, sort) VALUES (?, '1.1', 1, '{"zh":"搬运","ja":"運ぶ"}', 0), (?, '1.2', 1, '{"zh":"存放","ja":"置く"}', 1)`, b.id, b.id)
	for i, l := range []struct {
		key, task string
		from, to  int
	}{{"move", "1.1", 1, 4}, {"pack", "1.1", 5, 7}, {"store", "1.2", 8, 8}, {"shelve", "1.2", 9, 12}, {"empty", "1.2", 0, -1}} {
		id := exec(`INSERT INTO lesson (bank_id, lesson_key, task_code, title, scope, services, sort) VALUES (?, ?, ?, ?, '{"zh":"范围","ja":"範囲"}', '["甲"]', ?)`,
			b.id, l.key, l.task, fmt.Sprintf(`{"zh":"%s 课","ja":"%s の回"}`, l.key, l.key), i)
		for no := l.from; no <= l.to; no++ {
			exec(`INSERT INTO lesson_question (question_id, lesson_id, is_main) VALUES (?, ?, 1)`, b.questions[no], id)
		}
		if l.key == "store" {
			exec(`INSERT INTO lesson_question (question_id, lesson_id, is_main) VALUES (?, ?, 0)`, b.questions[3], id)
		}
	}
	for _, no := range featuredNos {
		exec(`UPDATE question SET featured = 1 WHERE id = ?`, b.questions[no])
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE x FROM lesson_question x JOIN lesson l ON l.id = x.lesson_id WHERE l.bank_id = ?`, b.id)
		_, _ = db.Exec(`DELETE FROM lesson WHERE bank_id = ?`, b.id)
		_, _ = db.Exec(`DELETE FROM lesson_task WHERE bank_id = ?`, b.id)
	})
}

func choosePool(t *testing.T, srv *Server, b *currencyBank, featuredOnly bool) {
	t.Helper()
	resp, err := srv.ChooseMyPracticePool(contextAs(t, b.me), api.ChooseMyPracticePoolRequestObject{Body: &api.ChooseMyPracticePoolJSONRequestBody{FeaturedOnly: featuredOnly}})
	if _, ok := resp.(api.ChooseMyPracticePool204Response); err != nil || !ok {
		t.Fatalf("切换：%T %v", resp, err)
	}
}

func homeOf(t *testing.T, srv *Server, b *currencyBank, known *bool) api.Home {
	t.Helper()
	ctx := httplocale.WithLocale(contextAs(t, b.me), "zh")
	resp, err := srv.GetMyHome(ctx, api.GetMyHomeRequestObject{Params: api.GetMyHomeParams{Bank: &b.slug, PracticePool: known}})
	if err != nil {
		t.Fatal(err)
	}
	return api.Home(resp.(api.GetMyHome200JSONResponse))
}

func roundsOf(t *testing.T, srv *Server, b *currencyBank, known *bool) []api.RandomRound {
	t.Helper()
	resp, err := srv.ListMyRandomRounds(contextAs(t, b.me), api.ListMyRandomRoundsRequestObject{Params: api.ListMyRandomRoundsParams{Bank: &b.slug, PracticePool: known}})
	if err != nil {
		t.Fatal(err)
	}
	return resp.(api.ListMyRandomRounds200JSONResponse)
}

// 切到只练精选之后，统计、地图、用语集、停用速查，以及不认得精选的客户端看到的一切，都一个字不差。
func TestPracticePoolLeavesEverythingElseAlone(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	studies := study.NewService(db, question.NewMySQLRepository(db))
	b := newCurrencyBank(t, db, "pool-stats")
	b.giveLessons(t, db)
	for i, no := range []int{1, 3, 5, 6, 8, 9} {
		b.attempt(t, db, no, no%2 == 0, 200-i, `{"mode":"year","noFrom":1,"noTo":12}`)
	}
	b.attempt(t, db, 7, false, 90, `{"mode":"random","seed":3,"count":5}`)
	b.attempt(t, db, 2, false, 50, `{"mode":"domain","tagIds":[`+fmt.Sprint(b.tags["甲"])+`]}`)

	before, aware := readCounts(t, srv, studies, b), b.plain(t, homeOf(t, srv, b, new(true)))
	choosePool(t, srv, b, true)
	after := readCounts(t, srv, studies, b)
	for _, name := range slices.Sorted(maps.Keys(before)) {
		if after[name] != before[name] {
			t.Errorf("%s：切到只练精选之后变了\n得到 %s\n原来 %s", name, after[name], before[name])
		}
	}
	// 开关确实打开了：认得精选的客户端看到的首页不一样。⛔ 没有这一步，上面全绿也可能只是没切成
	if got := b.plain(t, homeOf(t, srv, b, new(true))); got == aware {
		t.Errorf("认得精选的客户端看到的首页应当变了：%s", got)
	}
	// 首页里的统计部分对认得精选的客户端也不变
	all, featured := homeOf(t, srv, b, nil), homeOf(t, srv, b, new(true))
	for name, pair := range map[string][2]any{
		"地图": {all.Map, featured.Map}, "先补": {all.Reinforce, featured.Reinforce}, "还没开始的": {all.Unstarted, featured.Unstarted},
	} {
		if b.plain(t, pair[0]) != b.plain(t, pair[1]) {
			t.Errorf("首页的%s不该受开关影响", name)
		}
	}
}

// 首页推荐与接着做：按开关给出处，位置和题数按那一批算。
func TestPracticePoolDecidesWhatHomeOffers(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "pool-home")
	b.giveLessons(t, db)
	for no := 1; no <= 6; no++ { // 一套题号做到第 6 题；精选里做过 1、2、5
		b.attempt(t, db, no, no == 5, 200-no, `{"mode":"year","noFrom":1,"noTo":12}`)
	}
	show := func(known *bool) string {
		t.Helper()
		h := homeOf(t, srv, b, known)
		var out []string
		for _, s := range h.OpenSets {
			out = append(out, fmt.Sprintf("%s %v %d/%d", s.Context.Mode, deref(s.Context.FeaturedOnly), s.Offset, s.Total))
		}
		for _, hl := range h.Highlights {
			if hl.Reason != api.HighlightResume {
				out = append(out, fmt.Sprintf("%s:%s/%s %v", hl.Topic.Name, hl.Context.Mode, deref(hl.Context.Status), deref(hl.Context.FeaturedOnly)))
			}
		}
		return strings.Join(out, " | ")
	}
	all := "year false 6/12 | 甲:pick/wrong false | 乙:domain/ false"
	if got := show(new(true)); got != all {
		t.Errorf("练全部时得到 %s\n期望 %s", got, all)
	}
	choosePool(t, srv, b, true)
	if got, want := show(new(true)), "year true 3/4 | 甲:pick/wrong true | 乙:domain/ true"; got != want {
		t.Errorf("只练精选时得到 %s\n期望 %s", got, want)
	}
	if got := show(nil); got != all {
		t.Errorf("不认得精选的客户端得到 %s\n期望 %s", got, all)
	}
	// 之后在精选里做的，不认得精选的客户端接着做时位置按全部的题算，同一批题不列两次
	b.attempt(t, db, 8, true, 10, `{"mode":"year","noFrom":1,"noTo":12,"featuredOnly":true}`)
	if got, want := show(nil), "year false 8/12 | 甲:pick/wrong false | 乙:domain/ false"; got != want {
		t.Errorf("精选里做过之后，不认得精选的客户端得到 %s\n期望 %s", got, want)
	}
	resp, err := srv.GetMyResume(contextAs(t, b.me), api.GetMyResumeRequestObject{Params: api.GetMyResumeParams{Bank: &b.slug}})
	if c := resp.(api.GetMyResume200JSONResponse).Cursor; err != nil || c == nil || c.Context.FeaturedOnly != nil || c.Offset != 8 || c.Total != 12 {
		t.Errorf("「继续」的位置应按全部的题算：%+v %v", c, err)
	}
	pool := homeOf(t, srv, b, new(true)).PracticePool
	if pool == nil || *pool != (api.PracticePool{FeaturedOnly: true, FeaturedCount: 4, QuestionCount: 12}) {
		t.Errorf("首页带的开关状态：%+v", pool)
	}
	if homeOf(t, srv, b, nil).PracticePool != nil {
		t.Error("没要就不给开关状态")
	}
}

// 推荐重做错的、没做过的时，那一批在精选里也得有题；一道精选都没有的考点照旧给全部的题。
func TestHomeOffersFeaturedSetsThatAreNotEmpty(t *testing.T) {
	cases := []struct {
		name     string
		featured []int
		wrong    []int // 做错的；甲其余的题都做对
		want     string
	}{
		{"精选里有做错的：重做它们", []int{1, 2}, []int{1, 3}, "pick/wrong true"},
		{"做错的都不在精选里：给这个考点的精选", []int{1, 2}, []int{3, 4}, "domain/ true"},
		{"这个考点没有精选：照旧", nil, []int{3, 4}, "pick/wrong false"},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := openTestDB(t)
			srv := newIntegrationServer(db)
			b := newCurrencyBank(t, db, fmt.Sprintf("pool-weak-%d", i))
			for _, no := range append([]int{12}, c.featured...) { // 12 属于乙：题库总归挑过精选
				if _, err := db.Exec(`UPDATE question SET featured = 1 WHERE id = ?`, b.questions[no]); err != nil {
					t.Fatal(err)
				}
			}
			for no := 1; no <= 4; no++ {
				b.attempt(t, db, no, !slices.Contains(c.wrong, no), 100-no, `{"mode":"due"}`)
			}
			choosePool(t, srv, b, true)
			for _, h := range homeOf(t, srv, b, new(true)).Highlights {
				if h.Reason != api.HighlightResume && h.Topic.Name == "甲" {
					if got := fmt.Sprintf("%s/%s %v", h.Context.Mode, deref(h.Context.Status), deref(h.Context.FeaturedOnly)); got != c.want {
						t.Errorf("得到 %s，期望 %s（%s）", got, c.want, h.Reason)
					}
					return
				}
			}
			t.Fatal("首页没有推荐「甲」，这一条什么也没验到")
		})
	}
}

// 随机：已经抽好的那一轮不因为开关变；从精选里抽的那几轮，题数按精选算，只给认得精选的客户端。
func TestRandomRoundsRememberTheirPool(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "pool-random")
	b.giveLessons(t, db)
	b.attempt(t, db, 1, true, 30, `{"mode":"random","seed":3,"count":10}`)
	b.attempt(t, db, 2, true, 20, `{"mode":"random","seed":3,"count":10,"featuredOnly":true}`)
	show := func(known *bool) string {
		var out []string
		for _, r := range roundsOf(t, srv, b, known) {
			out = append(out, fmt.Sprintf("%v %d/%d", deref(r.Context.FeaturedOnly), r.Answered, r.Total))
		}
		return strings.Join(out, " | ")
	}
	for _, on := range []bool{false, true} {
		choosePool(t, srv, b, on)
		if got, want := show(new(true)), "true 1/4 | false 1/10"; got != want {
			t.Errorf("开关 %v：得到 %s，期望 %s", on, got, want)
		}
		if got, want := show(nil), "false 1/10"; got != want {
			t.Errorf("开关 %v：不认得精选的客户端得到 %s，期望 %s", on, got, want)
		}
	}
	for _, s := range homeOf(t, srv, b, nil).OpenSets {
		if s.Context.FeaturedOnly != nil || s.Total != 10 {
			t.Errorf("不认得精选的客户端不该拿到从精选里抽的那一轮：%+v", s)
		}
	}
}

// 列表、小结、一题一格：精选与课是同一套过滤里的两个条件，和其余条件取交集。
func TestFeaturedAndLessonConditions(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "pool-lists")
	b.giveLessons(t, db)
	b.attempt(t, db, 1, false, 20, `{"mode":"all"}`)
	b.attempt(t, db, 3, false, 19, `{"mode":"all"}`)
	b.attempt(t, db, 5, true, 18, `{"mode":"all"}`)
	for _, no := range []int{2, 4, 7} {
		if _, err := db.Exec(`INSERT INTO bookmark (user_id, question_id, created_at) VALUES (?, ?, UTC_TIMESTAMP())`, b.me, b.questions[no]); err != nil {
			t.Fatal(err)
		}
	}
	b.retire(t, db, "tape-robot", 7)
	ctx := httplocale.WithLocale(contextAs(t, b.me), "zh")
	yes, two, six, wrong := true, 2, 6, api.ListQuestionsParamsMode("wrong")
	lesson := func(key string) *string { return &key }
	yi := []int64{b.tags["乙"]}
	for _, c := range []struct {
		name   string
		params api.ListQuestionsParams
		want   string
	}{
		{"只要精选", api.ListQuestionsParams{Featured: &yes}, "1 2 5 8"},
		{"一段题号里的精选", api.ListQuestionsParams{Featured: &yes, NoFrom: &two, NoTo: &six}, "2 5"},
		{"一个考点里的精选", api.ListQuestionsParams{Featured: &yes, AnyTag: &yi}, "5 8"},
		{"做错的里的精选", api.ListQuestionsParams{Featured: &yes, Mode: &wrong}, "1"},
		{"收藏里的精选", api.ListQuestionsParams{Featured: &yes, Bookmarked: &yes}, "2"},
		{"一课：沾边的不算", api.ListQuestionsParams{Lesson: lesson("store")}, "8"},
		{"一课：停用的不算", api.ListQuestionsParams{Lesson: lesson("pack")}, "5 6"},
		{"一课里的精选", api.ListQuestionsParams{Lesson: lesson("move"), Featured: &yes}, "1 2"},
		{"没有题的课", api.ListQuestionsParams{Lesson: lesson("empty")}, ""},
		{"没有这一课", api.ListQuestionsParams{Lesson: lesson("nowhere")}, ""},
	} {
		list, err := srv.ListQuestions(ctx, api.ListQuestionsRequestObject{Slug: b.slug, Params: c.params})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		page := list.(api.ListQuestions200JSONResponse)
		var summary api.SummarizeQuestionsParams
		var status api.ListQuestionStatusesParams
		copyParams(t, c.params, &summary)
		copyParams(t, c.params, &status)
		sum, err := srv.SummarizeQuestions(ctx, api.SummarizeQuestionsRequestObject{Slug: b.slug, Params: summary})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		set, err := srv.ListQuestionStatuses(ctx, api.ListQuestionStatusesRequestObject{Slug: b.slug, Params: status})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var listed, cells []string
		for _, q := range page.Items {
			listed = append(listed, fmt.Sprint(q.ExternalNo))
		}
		for _, it := range set.(api.ListQuestionStatuses200JSONResponse).Items {
			cells = append(cells, fmt.Sprint(it.ExternalNo))
		}
		if got := strings.Join(listed, " "); got != c.want || strings.Join(cells, " ") != c.want {
			t.Errorf("%s：列表 %q，格子 %q，期望 %q", c.name, got, strings.Join(cells, " "), c.want)
		}
		if got := sum.(api.SummarizeQuestions200JSONResponse).Total; got != len(listed) || page.Total != got {
			t.Errorf("%s：小结 %d 题，列表 %d 题，应为 %d", c.name, got, page.Total, len(listed))
		}
	}
	// 随机：先只留精选再取前几题，⛔ 不是先抽几题再从里面留精选
	seed, take := int64(7), 3
	list, err := srv.ListQuestions(ctx, api.ListQuestionsRequestObject{Slug: b.slug, Params: api.ListQuestionsParams{Featured: &yes, Seed: &seed, Take: &take}})
	if err != nil {
		t.Fatal(err)
	}
	page := list.(api.ListQuestions200JSONResponse)
	for _, q := range page.Items {
		if !slices.Contains(featuredNos, q.ExternalNo) {
			t.Errorf("随机抽到了不是精选的第 %d 题", q.ExternalNo)
		}
	}
	if page.Total != 3 || len(page.Items) != 3 {
		t.Errorf("精选有 4 题，抽 3 题应得 3 题：%d", page.Total)
	}
}

// 考点页：要练的那批题按开关给；这个考点做得怎样、每道题的对错始终按全部的题算。
func TestTopicPageFollowsThePool(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "pool-topic")
	b.giveLessons(t, db)
	// 乙 = 3 和 5–12，精选是 5、8
	for no, correct := range map[int]bool{3: false, 5: false, 6: true} {
		b.attempt(t, db, no, correct, 100-no, fmt.Sprintf(`{"mode":"domain","tagIds":[%d]}`, b.tags["乙"]))
	}
	ctx := httplocale.WithLocale(contextAs(t, b.me), "zh")
	show := func(topic string, known *bool) string {
		t.Helper()
		resp, err := srv.GetTopic(ctx, api.GetTopicRequestObject{Slug: b.slug, TagId: b.tags[topic], Params: api.GetTopicParams{PracticePool: known}})
		if err != nil {
			t.Fatal(err)
		}
		p := resp.(api.GetTopic200JSONResponse)
		return fmt.Sprintf("%d题 %s 精选%d 练[%s] %s@%d%v 错%d%v 没做%d%v", p.Topic.QuestionCount, *p.Topic.Marks, *p.FeaturedCount, deref(p.PracticeMarks),
			p.Next.Kind, p.Next.Offset, deref(p.Next.Context.FeaturedOnly), p.Wrong.Count, deref(p.Wrong.Context.FeaturedOnly), p.Unseen.Count, deref(p.Unseen.Context.FeaturedOnly))
	}
	all := "9题 xxy------ 精选2 练[%s] resume@3false 错2false 没做6false"
	if got, want := show("乙", new(true)), fmt.Sprintf(all, "xxy------"); got != want {
		t.Errorf("练全部时得到 %s\n期望 %s", got, want)
	}
	choosePool(t, srv, b, true)
	if got, want := show("乙", new(true)), "9题 xxy------ 精选2 练[x-] resume@1true 错1true 没做1true"; got != want {
		t.Errorf("只练精选时得到 %s\n期望 %s", got, want)
	}
	if got, want := show("乙", nil), fmt.Sprintf(all, ""); got != want {
		t.Errorf("不认得精选的客户端得到 %s\n期望 %s", got, want)
	}
	if _, err := db.Exec(`UPDATE question SET featured = 0 WHERE id IN (?, ?)`, b.questions[1], b.questions[2]); err != nil {
		t.Fatal(err)
	}
	if got, want := show("甲", new(true)), "4题 --x- 精选0 练[--x-] resume@0false 错1false 没做3false"; got != want {
		t.Errorf("一道精选都没有的考点照旧：得到 %s\n期望 %s", got, want)
	}
}

// 两个叫法并成一个考点：拿旧的 id 来，取题、考点页、首页接着做都落到现在那一个；标签列表里只有规范名，带着别的叫法。
func TestMergedTopicIsFoundByItsOldID(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "merged-topic")
	ctx := httplocale.WithLocale(contextAs(t, b.me), "zh")
	res, err := db.Exec(`INSERT INTO tag (bank_id, type, value, merged_into) SELECT bank_id, 'topic', '乙的旧名', id FROM tag WHERE id = ?`, b.tags["乙"])
	if err != nil {
		t.Fatal(err)
	}
	old, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	now := b.tags["乙"]
	numbers := func(p api.ListQuestionsParams) string {
		t.Helper()
		resp, err := srv.ListQuestions(ctx, api.ListQuestionsRequestObject{Slug: b.slug, Params: p})
		if err != nil {
			t.Fatal(err)
		}
		var out []int
		for _, q := range resp.(api.ListQuestions200JSONResponse).Items {
			out = append(out, q.ExternalNo)
		}
		return fmt.Sprint(out)
	}
	want := numbers(api.ListQuestionsParams{AnyTag: &[]int64{now}})
	if want != "[3 5 6 7 8 9 10 11 12]" {
		t.Fatalf("对照：考点乙的题是 %s", want)
	}
	for name, p := range map[string]api.ListQuestionsParams{
		"并集": {AnyTag: &[]int64{old}}, "交集": {Tag: &[]int64{old}}, "两个 id 都给": {Tag: &[]int64{old, now}}, "限定在": {WithinTag: &[]int64{old}},
	} {
		if got := numbers(p); got != want {
			t.Errorf("%s：得到 %s，期望 %s", name, got, want)
		}
	}
	if got := numbers(api.ListQuestionsParams{Tag: &[]int64{now, 1 << 60}}); got != "[]" {
		t.Errorf("不存在的标签与谁都没有交集：%s", got)
	}

	// 旧出处里是旧 id，新旧两批是同一批
	b.attempt(t, db, 5, true, 30, fmt.Sprintf(`{"mode":"domain","tagIds":[%d]}`, old))
	b.attempt(t, db, 3, true, 60, fmt.Sprintf(`{"mode":"domain","tagIds":[%d]}`, now))
	page, err := srv.GetTopic(ctx, api.GetTopicRequestObject{Slug: b.slug, TagId: old})
	if err != nil {
		t.Fatal(err)
	}
	topic, ok := page.(api.GetTopic200JSONResponse)
	if !ok || topic.Topic.TagIds[0] != now || topic.Next.Offset != 2 {
		t.Errorf("旧 id 的考点页应是现在那个考点、接着第 3 题：%T %s", page, jsonOf(t, page))
	}
	home, err := srv.GetMyHome(ctx, api.GetMyHomeRequestObject{Params: api.GetMyHomeParams{Bank: &b.slug}})
	if err != nil {
		t.Fatal(err)
	}
	sets := home.(api.GetMyHome200JSONResponse).OpenSets
	if len(sets) != 1 || len(sets[0].Tags) != 1 || sets[0].Tags[0].Name != "乙" || sets[0].Offset != 2 {
		t.Errorf("首页只该有一批「乙」，接着第 3 题：%s", jsonOf(t, sets))
	}
	tags, err := srv.ListBankTags(ctx, api.ListBankTagsRequestObject{Slug: b.slug})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range tags.(api.ListBankTags200JSONResponse) {
		if x.Type == api.TagTypeTopic {
			names = append(names, fmt.Sprint(x.Name, deref(x.Aliases)))
		}
	}
	if got := fmt.Sprint(names); !strings.Contains(got, "乙[乙的旧名]") || strings.Count(got, "旧名") != 1 {
		t.Errorf("标签列表：%s", got)
	}
}

// 本人的收藏与上次对错单独取；说了不要的，题目详情里就没有。
func TestQuestionStateIsServedApart(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "question-state")
	ctx := contextAs(t, b.me)
	state := func() string {
		t.Helper()
		resp, err := srv.GetMyQuestionState(ctx, api.GetMyQuestionStateRequestObject{QuestionId: b.questions[1]})
		if err != nil {
			t.Fatal(err)
		}
		got := resp.(api.GetMyQuestionState200JSONResponse)
		return strings.TrimSpace(fmt.Sprintf("%v %s", got.Bookmarked, jsonOf(t, got.LastCorrect)))
	}
	bookmarked := func(mine *bool) *bool {
		t.Helper()
		resp, err := srv.GetQuestion(ctx, api.GetQuestionRequestObject{Id: b.questions[1], Params: api.GetQuestionParams{Mine: mine}})
		if err != nil {
			t.Fatal(err)
		}
		return resp.(api.GetQuestion200JSONResponse).Bookmarked
	}
	if got := state(); got != "false null" {
		t.Errorf("什么都没有时：%s", got)
	}
	b.attempt(t, db, 1, true, 20, `{"mode":"all"}`)
	b.attempt(t, db, 1, false, 10, `{"mode":"all"}`)
	if _, err := srv.AddBookmark(ctx, api.AddBookmarkRequestObject{QuestionId: b.questions[1]}); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != "true false" {
		t.Errorf("收藏了、最近一次做错：%s", got)
	}
	if got := bookmarked(nil); got == nil || !*got {
		t.Error("没说的客户端照旧在题目详情里拿到收藏")
	}
	if got := bookmarked(new(false)); got != nil {
		t.Error("说了不要本人的，就不该有收藏")
	}
	if resp, err := srv.GetMyQuestionState(ctx, api.GetMyQuestionStateRequestObject{QuestionId: 1}); err != nil {
		t.Fatal(err)
	} else if _, ok := resp.(api.GetMyQuestionState404JSONResponse); !ok {
		t.Errorf("没有这道题应是 404：%T", resp)
	}
}

// 课：域 → 任务 → 课，题数与做得怎样按这一课全部的题算，出处按开关给。
func TestBankLessons(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "lessons")
	ctx := httplocale.WithLocale(contextAs(t, b.me), "ja")
	load := func() api.BankLessons {
		t.Helper()
		resp, err := srv.GetBankLessons(ctx, api.GetBankLessonsRequestObject{Slug: b.slug})
		if err != nil {
			t.Fatal(err)
		}
		return api.BankLessons(resp.(api.GetBankLessons200JSONResponse))
	}
	lessonCount := func() int {
		resp, err := srv.GetBank(ctx, api.GetBankRequestObject{Slug: b.slug})
		if err != nil {
			t.Fatal(err)
		}
		return *resp.(api.GetBank200JSONResponse).Stats.LessonCount
	}
	// 没有课的题库：空的，也没有开关
	if got := load(); got.Domains == nil || len(got.Domains) != 0 || got.PracticePool != (api.PracticePool{QuestionCount: 12}) || lessonCount() != 0 {
		t.Errorf("没有课的题库：%+v，%d 课", got, lessonCount())
	}

	b.giveLessons(t, db)
	b.attempt(t, db, 1, false, 30, `{"mode":"all"}`)
	b.attempt(t, db, 1, true, 20, `{"mode":"all"}`) // 改对了：按最近一次算
	b.attempt(t, db, 2, false, 10, `{"mode":"all"}`)
	b.attempt(t, db, 3, true, 10, `{"mode":"all"}`)
	b.retire(t, db, "tape-robot", 12)
	show := func() string {
		var out []string
		for _, d := range load().Domains {
			out = append(out, fmt.Sprintf("[%d]", d.Number))
			for _, task := range d.Tasks {
				out = append(out, task.Code+" "+task.Name)
				for _, l := range task.Lessons {
					rate := "-"
					if l.Rate != nil {
						rate = fmt.Sprint(*l.Rate)
					}
					if l.Practice.Mode != api.DrillContextModeDomain || *l.Practice.Lesson != l.Key || (*l.Practice.TagIds)[0] != b.tags["domain-1"] {
						t.Errorf("%s 的出处：%+v", l.Key, l.Practice)
					}
					out = append(out, fmt.Sprintf("%s=%s %d题%d精选 做%d对%d %s 练%d%v从%d", l.Key, l.Title, l.QuestionCount, l.FeaturedCount, l.AnsweredCount, l.CorrectCount, rate,
						l.PracticeCount, deref(l.Practice.FeaturedOnly), l.PracticeOffset))
				}
			}
		}
		return strings.Join(out, "\n")
	}
	want := `[1]
1.1 運ぶ
move=move の回 4题2精选 做3对2 67 练4false从3
pack=pack の回 3题1精选 做0对0 - 练3false从0
1.2 置く
store=store の回 1题1精选 做0对0 - 练1false从0
shelve=shelve の回 3题0精选 做0对0 - 练3false从0
empty=empty の回 0题0精选 做0对0 - 练0false从0`
	if got := show(); got != want {
		t.Errorf("得到\n%s\n期望\n%s", got, want)
	}
	if lessonCount() != 5 {
		t.Errorf("应有 5 课：%d", lessonCount())
	}
	choosePool(t, srv, b, true)
	featured := strings.NewReplacer("练4false从3", "练2true从0", "练3false从0\n1.2", "练1true从0\n1.2", "练1false", "练1true").Replace(want)
	if got := show(); got != featured { // 没有精选的「摆」照旧给全部的题
		t.Errorf("只练精选时得到\n%s\n期望\n%s", got, featured)
	}
}

// 只练精选时，一批题里一道精选都没有就照旧接着做全部的；会缩短的集合空了就是做完了，⛔ 不再退回全部。
func TestOpenSetsWithoutFeaturedQuestions(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "pool-empty")
	b.giveLessons(t, db)
	b.attempt(t, db, 9, true, 20, fmt.Sprintf(`{"mode":"domain","tagIds":[%d],"lesson":"shelve"}`, b.tags["domain-1"]))
	b.attempt(t, db, 3, false, 10, `{"mode":"pick","status":"wrong"}`)
	show := func() string {
		var out []string
		for _, s := range homeOf(t, srv, b, new(true)).OpenSets {
			out = append(out, fmt.Sprintf("%s %v %d/%d", s.Context.Mode, deref(s.Context.FeaturedOnly), s.Offset, s.Total))
		}
		return strings.Join(out, " | ")
	}
	if got, want := show(), "pick false 0/1 | domain false 1/4"; got != want {
		t.Errorf("练全部时得到 %s，期望 %s", got, want)
	}
	choosePool(t, srv, b, true)
	if got, want := show(), "domain false 1/4"; got != want {
		t.Errorf("只练精选时得到 %s，期望 %s", got, want)
	}
}

// 题目详情说它归在哪一课；按课练能接着做。
func TestQuestionAndOpenSetNameTheirLesson(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "lesson-names")
	ctx := httplocale.WithLocale(contextAs(t, b.me), "zh")
	lessonsOf := func(no int) []api.QuestionLesson {
		t.Helper()
		resp, err := srv.GetQuestion(ctx, api.GetQuestionRequestObject{Id: b.questions[no]})
		if err != nil {
			t.Fatal(err)
		}
		return *resp.(api.GetQuestion200JSONResponse).Lessons
	}
	if got := lessonsOf(3); got == nil || len(got) != 0 {
		t.Errorf("没有课的题库给空数组：%+v", got)
	}
	b.giveLessons(t, db)
	if got, want := fmt.Sprint(lessonsOf(3)), "[{move true move 课} {store false store 课}]"; got != want {
		t.Errorf("得到 %s，期望 %s", got, want)
	}
	b.attempt(t, db, 2, true, 5, fmt.Sprintf(`{"mode":"domain","tagIds":[%d],"lesson":"move"}`, b.tags["domain-1"]))
	sets := homeOf(t, srv, b, new(true)).OpenSets
	if len(sets) != 1 || deref(sets[0].LessonTitle) != "move 课" || sets[0].Offset != 2 || sets[0].Total != 4 {
		t.Errorf("按课练的接着做：%+v", sets)
	}
}
