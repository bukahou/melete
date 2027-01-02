package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/study"
	"github.com/bukahou/melete/backend/internal/userid"
)

// currencyBank 是造好的一个题库：12 道题，挂着考纲域、考点与术语，me 做过其中的大半。
type currencyBank struct {
	slug      string
	id        int64
	questions map[int]int64 // 题号 → 题目 id
	tags      map[string]int64
	terms     map[string]int64
	me        userid.UserID
	idNames   map[int64]string // 造数据时指定的 id → 名字，比较两个题库的响应时用
}

// retiredNos 是要标成停用的题：3 做错过，7 没做过，10 做对过。
var retiredNos = []int{3, 7, 10}

// newCurrencyBank 造题库；without 里的题号一开始就没有。
func newCurrencyBank(t *testing.T, db *sqlx.DB, name string, without ...int) *currencyBank {
	t.Helper()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// id 自己指定成很大的数：响应里的数字一看就知道是 id 还是题数，不会认错
	next := 7_000_000_000_000 + time.Now().UnixNano()%1e9*1000
	newID := func() int64 { next++; return next }
	b := &currencyBank{slug: fmt.Sprintf("t-currency-%s-%d", name, next), id: newID(), questions: map[int]int64{},
		tags: map[string]int64{}, terms: map[string]int64{}, idNames: map[int64]string{}}
	b.idNames[b.id] = "题库"
	exec(`INSERT INTO bank (id, slug, name, locale, kind, visibility, meta) VALUES (?, ?, '题库', 'zh', 'cert', 'public', ?)`, b.id, b.slug,
		`{"passScore":720,"maxScore":1000,"topicFamilies":[{"name":{"zh":"一类"},"topics":["甲","乙"]}]}`)
	var nos []int
	for no := 1; no <= 12; no++ {
		if slices.Contains(without, no) {
			continue
		}
		id := newID()
		nos = append(nos, no)
		b.questions[no], b.idNames[id] = id, fmt.Sprintf("题%d", no)
		exec(`INSERT INTO question (id, bank_id, external_no, stem, kind, pick_count) VALUES (?, ?, ?, ?, 'single', 1)`, id, b.id, no, fmt.Sprintf("题干 %d", no))
		exec(`INSERT INTO explanation (question_id, source, locale, body) VALUES (?, 'ai', 'zh', '解析')`, id)
		vote := "A"
		if no <= 4 { // 前四题：标注与投票不一致
			vote = "B"
		}
		exec(`INSERT INTO answer_claim (question_id, source, answer) VALUES (?, 'bank_label', 'A'), (?, 'community_vote', ?)`, id, id, vote)
	}
	tag := func(typ, value string, on func(no int) bool) {
		id := newID()
		b.tags[value], b.idNames[id] = id, value
		exec(`INSERT INTO tag (id, bank_id, type, value) VALUES (?, ?, ?, ?)`, id, b.id, typ, value)
		for _, no := range nos {
			if on(no) {
				exec(`INSERT INTO question_tag (question_id, tag_id) VALUES (?, ?)`, b.questions[no], id)
			}
		}
	}
	tag("domain", "domain-1", func(int) bool { return true })
	tag("topic", "甲", func(no int) bool { return no <= 4 })
	tag("topic", "乙", func(no int) bool { return no == 3 || no > 4 })
	for name, category := range map[string]string{"术语": "甲"} {
		id := newID()
		b.terms[name], b.idNames[id] = id, name
		exec(`INSERT INTO term (id, bank_id, slug, names, definition, category) VALUES (?, ?, ?, ?, '{}', ?)`, id, b.id, name, fmt.Sprintf(`{"zh":%q}`, name), category)
		for _, no := range nos {
			if no <= 4 {
				exec(`INSERT INTO term_question (term_id, question_id) VALUES (?, ?)`, id, b.questions[no])
			}
		}
	}
	raw, _ := userid.New()
	b.me = userid.UserID(raw)
	exec(`INSERT INTO users (id, username, status, created_at, updated_at) VALUES (?, ?, 1, UTC_TIMESTAMP(), UTC_TIMESTAMP())`, b.me, b.slug)
	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE x FROM question_currency x JOIN question q ON q.id = x.question_id WHERE q.bank_id = ?`,
			`DELETE FROM currency_item WHERE bank_id = ?`,
			`DELETE x FROM term_question x JOIN question q ON q.id = x.question_id WHERE q.bank_id = ?`, `DELETE FROM term WHERE bank_id = ?`,
			`DELETE x FROM question_tag x JOIN question q ON q.id = x.question_id WHERE q.bank_id = ?`, `DELETE FROM tag WHERE bank_id = ?`,
			`DELETE x FROM explanation x JOIN question q ON q.id = x.question_id WHERE q.bank_id = ?`,
			`DELETE x FROM answer_claim x JOIN question q ON q.id = x.question_id WHERE q.bank_id = ?`,
			`DELETE FROM question WHERE bank_id = ?`, `DELETE FROM bank WHERE id = ?`,
		} {
			_, _ = db.Exec(q, b.id)
		}
		for _, table := range []string{"attempt", "card", "bookmark"} {
			_, _ = db.Exec(`DELETE FROM `+table+` WHERE user_id = ?`, b.me)
		}
		_, _ = db.Exec(`DELETE FROM users WHERE id = ?`, b.me)
	})
	return b
}

// attempt 记一次作答；at 是往前多少分钟。这个题库里没有的题号跳过。
func (b *currencyBank) attempt(t *testing.T, db *sqlx.DB, no int, correct bool, minutesAgo int, context string) {
	t.Helper()
	id, ok := b.questions[no]
	if !ok {
		return
	}
	rating := 3
	if !correct {
		rating = 1
	}
	if _, err := db.Exec(`INSERT INTO attempt (user_id, question_id, chosen, correct, rating, context, created_at)
		VALUES (?, ?, 'A', ?, ?, ?, UTC_TIMESTAMP() - INTERVAL ? MINUTE)`, b.me, id, correct, rating, context, minutesAgo); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO card (user_id, question_id, state, due, stability, difficulty, reps, lapses)
		VALUES (?, ?, 2, UTC_TIMESTAMP() - INTERVAL 1 HOUR, 1, 5, 1, 0) ON DUPLICATE KEY UPDATE reps = reps + 1`, b.me, id); err != nil {
		t.Fatal(err)
	}
}

// retire 给这几题挂上一条停用标记，效果与导入器写的一样。
func (b *currencyBank) retire(t *testing.T, db *sqlx.DB, key string, nos ...int) {
	t.Helper()
	r, err := db.Exec(`INSERT INTO currency_item (bank_id, item_key, kind, stage, closed_on, ended_on, name, about, replacement, exam_status, exam_name, sources, checked_on, sort)
		VALUES (?, ?, 'retired', 'ending', '2020-01-02', '2099-01-02', '{"zh":"磁带机器人","ja":"テープロボット"}', '{"zh":"搬磁带","ja":"テープを運ぶ"}',
		        NULL, 'not_listed', NULL, '[{"url":"https://example.com/tape","quote":"no longer"}]', '2026-01-02', 1)`, b.id, key)
	if err != nil {
		t.Fatal(err)
	}
	item, _ := r.LastInsertId()
	for _, no := range nos {
		if _, err := db.Exec(`INSERT INTO question_currency (question_id, item_id) VALUES (?, ?)`, b.questions[no], item); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`UPDATE question SET retired = 1 WHERE id = ?`, b.questions[no]); err != nil {
			t.Fatal(err)
		}
	}
}

var longNumber = regexp.MustCompile(`\d{12,}`)

// plain 把响应里这个题库特有的 id 与网址标识换成名字，两个题库的响应就能直接比。
func (b *currencyBank) plain(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	out := longNumber.ReplaceAllStringFunc(strings.ReplaceAll(string(raw), b.slug, "题库"), func(s string) string {
		id, _ := strconv.ParseInt(s, 10, 64)
		if name, ok := b.idNames[id]; ok {
			return strconv.Quote(name)
		}
		return s
	})
	return regexp.MustCompile(`"(lastAt|asOf|lastActiveAt)":"[^"]*"`).ReplaceAllString(out, `"$1":""`)
}

// readCounts 把所有会数题、算正确率、抽题的接口各读一遍。
func readCounts(t *testing.T, srv *Server, studies study.Service, b *currencyBank) map[string]string {
	t.Helper()
	ctx := httplocale.WithLocale(contextAs(t, b.me), "zh")
	out := map[string]string{}
	add := func(name string, v any, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out[name] = b.plain(t, v)
	}
	// ---- 题库一侧 ----
	detail, err := srv.GetBank(ctx, api.GetBankRequestObject{Slug: b.slug})
	stats := detail.(api.GetBank200JSONResponse).Stats
	stats.RetiredCount = nil // 有没有标记，两个题库本来就不同
	add("题库详情", stats, err)
	tags, err := srv.ListBankTags(ctx, api.ListBankTagsRequestObject{Slug: b.slug})
	add("标签表", tags, err)
	catalog, err := srv.ListTopics(ctx, api.ListTopicsRequestObject{Slug: b.slug})
	add("考点总览", catalog, err)
	for _, name := range []string{"甲", "乙"} {
		page, err := srv.GetTopic(ctx, api.GetTopicRequestObject{Slug: b.slug, TagId: b.tags[name]})
		add("考点页 "+name, page, err)
	}
	terms, err := srv.ListTerms(ctx, api.ListTermsRequestObject{Slug: b.slug})
	add("术语表", terms, err)
	term, err := srv.GetTerm(ctx, api.GetTermRequestObject{Id: b.terms["术语"]})
	add("术语页", term, err)
	// ---- 我的 ----
	progress, err := srv.GetMyProgress(ctx, api.GetMyProgressRequestObject{Params: api.GetMyProgressParams{Bank: &b.slug}})
	p := api.Progress(progress.(api.GetMyProgress200JSONResponse))
	p.AttemptCount, p.AttemptCorrectCount = 0, 0 // 作答次数照旧算，另外验
	add("进度、预计与近期正确率", p, err)
	tagStats, err := srv.GetMyTagStats(ctx, api.GetMyTagStatsRequestObject{Params: api.GetMyTagStatsParams{Bank: &b.slug, Type: "domain", MinAttempts: new(int)}})
	add("考纲域正确率", tagStats, err)
	topicMap, err := srv.GetMyTopicMap(ctx, api.GetMyTopicMapRequestObject{Params: api.GetMyTopicMapParams{Bank: &b.slug}})
	add("知识地图", topicMap, err)
	home, err := srv.GetMyHome(ctx, api.GetMyHomeRequestObject{Params: api.GetMyHomeParams{Bank: &b.slug}})
	h := home.(api.GetMyHome200JSONResponse)
	// 随机那一轮做到第几题跟着题目 id 走，两个题库本来就不同，不比
	h.OpenSets = slices.DeleteFunc(h.OpenSets, func(o api.OpenSet) bool { return o.Context.Mode == api.DrillContextModeRandom })
	add("首页", h, err)
	resume, err := srv.GetMyResume(ctx, api.GetMyResumeRequestObject{Params: api.GetMyResumeParams{Bank: &b.slug}})
	add("继续学习", resume, err)
	rounds, err := srv.ListMyRandomRounds(ctx, api.ListMyRandomRoundsRequestObject{Params: api.ListMyRandomRoundsParams{Bank: &b.slug}})
	add("随机的几轮", rounds, err)
	activity, err := srv.GetMyActivity(ctx, api.GetMyActivityRequestObject{Params: api.GetMyActivityParams{Bank: &b.slug}})
	a := activity.(api.GetMyActivity200JSONResponse)
	add("作答推移的正确率", a.Total.Rate, err)
	due, err := studies.LoadDueSummary(ctx, b.me)
	add("到期提醒", slices.DeleteFunc(due, func(d study.DueSummary) bool { return d.BankSlug != b.slug }), err)
	// ---- 一批一批的题 ----
	no, seed, take, session, yes := 1, int64(5), 9, "", true
	to, termID, anyTag := 11, b.terms["术语"], []int64{b.tags["乙"]}
	mode := func(m string) *api.ListQuestionsParamsMode { v := api.ListQuestionsParamsMode(m); return &v }
	for name, q := range map[string]api.ListQuestionsParams{
		"全部": {}, "一组题号": {NoFrom: &no, NoTo: &to}, "一套卷子": {Session: &session}, "按考点": {AnyTag: &anyTag}, "按术语": {Term: &termID},
		"错题重做": {Mode: mode("wrong")}, "没做过": {Mode: mode("unseen")}, "没把握": {Mode: mode("unsure")}, "到期复习": {Mode: mode("due")}, "有分歧": {Contested: &yes},
	} {
		list, err := srv.ListQuestions(ctx, api.ListQuestionsRequestObject{Slug: b.slug, Params: q})
		add("题目列表 "+name, list, err)
		var params api.SummarizeQuestionsParams
		var status api.ListQuestionStatusesParams
		copyParams(t, q, &params)
		copyParams(t, q, &status)
		sum, err := srv.SummarizeQuestions(ctx, api.SummarizeQuestionsRequestObject{Slug: b.slug, Params: params})
		add("小结 "+name, sum, err)
		set, err := srv.ListQuestionStatuses(ctx, api.ListQuestionStatusesRequestObject{Slug: b.slug, Params: status})
		add("一题一格 "+name, set, err)
	}
	// 打乱的次序跟着题目 id 走，两个题库抽到的题不同：只比题数。取的比全部多，抽得到停用的就会多出来
	take = 12
	random, err := srv.ListQuestions(ctx, api.ListQuestionsRequestObject{Slug: b.slug, Params: api.ListQuestionsParams{Seed: &seed, Take: &take}})
	add("随机抽题的题数", random.(api.ListQuestions200JSONResponse).Total, err)
	return out
}

// copyParams 把同名的查询参数抄过去：三个接口的条件是同一套。
func copyParams(t *testing.T, from, to any) {
	t.Helper()
	src, dst := reflect.ValueOf(from), reflect.ValueOf(to).Elem()
	for i := range src.NumField() {
		field := dst.FieldByName(src.Type().Field(i).Name)
		if value := src.Field(i); field.IsValid() && value.Kind() == reflect.Pointer && !value.IsNil() {
			made := reflect.New(field.Type().Elem())
			made.Elem().Set(value.Elem().Convert(field.Type().Elem()))
			field.Set(made)
		}
	}
}

// 停用的题不计数、不被抽到：标记之后，每个接口给出的都与「压根没有这几道题」的题库一样。
// 标记之前每个接口都与它不同 —— 证明这几道题确实会影响这个接口，⛔ 不是两边都没算到。
func TestRetiredQuestionsDoNotCount(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	studies := study.NewService(db, question.NewMySQLRepository(db))
	marked, twin := newCurrencyBank(t, db, "marked"), newCurrencyBank(t, db, "twin", retiredNos...)
	year, random := `{"mode":"year","noFrom":1,"noTo":12}`, `{"mode":"random","seed":3,"count":12}`
	for _, b := range []*currencyBank{marked, twin} {
		for i, a := range []struct {
			no      int
			correct bool
		}{{1, false}, {3, false}, {10, false}, {2, false}, {4, true}, {5, true}, {6, false}, {1, true}, {8, true}, {9, true}, {3, false}, {4, true}, {10, true}, {5, true}} {
			b.attempt(t, db, a.no, a.correct, 300-i, year)
		}
		b.attempt(t, db, 3, false, 102, random)
		b.attempt(t, db, 8, true, 101, random)
		b.attempt(t, db, 2, false, 100, year)
	}
	want := readCounts(t, srv, studies, twin)
	before := readCounts(t, srv, studies, marked)
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if before[name] == want[name] {
			t.Errorf("%s：标记之前就与没有这几道题时一样，这一项什么也没验到\n%s", name, want[name])
		}
	}
	marked.retire(t, db, "tape-robot", retiredNos...)
	after := readCounts(t, srv, studies, marked)
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if after[name] != want[name] {
			t.Errorf("%s：停用的题还在算\n得到 %s\n期望 %s", name, after[name], want[name])
		}
	}

	// 做过的记录还在：次数照旧算，看得到
	ctx := httplocale.WithLocale(contextAs(t, marked.me), "zh")
	resp, err := srv.GetMyProgress(ctx, api.GetMyProgressRequestObject{Params: api.GetMyProgressParams{Bank: &marked.slug}})
	if p, ok := resp.(api.GetMyProgress200JSONResponse); err != nil || !ok || p.AttemptCount != 17 {
		t.Errorf("作答次数应仍是 17：%+v %v", p, err)
	}
	if a, err := srv.GetMyActivity(ctx, api.GetMyActivityRequestObject{Params: api.GetMyActivityParams{Bank: &marked.slug}}); err != nil {
		t.Fatal(err)
	} else if total := a.(api.GetMyActivity200JSONResponse).Total; total.AttemptCount != 17 || total.CorrectCount+total.WrongCount != 17 {
		t.Errorf("作答推移的次数应仍是 17：%+v", total)
	}
}

// 停用的题占着自己的题号：格子里有它、不计数，其余的格子知道自己在题目列表里排第几；题号范围不因它停用而变。
func TestRetiredQuestionsKeepTheirPlace(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "place")
	for no := 1; no <= 3; no++ {
		b.attempt(t, db, no, true, 100-no, `{"mode":"year","noFrom":1,"noTo":12}`)
	}
	b.retire(t, db, "tape-robot", 3, 4, 12)
	ctx := httplocale.WithLocale(contextAs(t, b.me), "zh")
	yes := true
	resp, err := srv.ListQuestionStatuses(ctx, api.ListQuestionStatusesRequestObject{Slug: b.slug, Params: api.ListQuestionStatusesParams{WithRetired: &yes}})
	if err != nil {
		t.Fatal(err)
	}
	set := resp.(api.ListQuestionStatuses200JSONResponse)
	var got []string
	for _, it := range set.Items {
		if it.Retired != nil {
			got = append(got, fmt.Sprintf("%d停", it.ExternalNo))
		} else {
			got = append(got, fmt.Sprintf("%d@%d", it.ExternalNo, *it.Offset))
		}
	}
	if want := "1@0 2@1 3停 4停 5@2 6@3 7@4 8@5 9@6 10@7 11@8 12停"; strings.Join(got, " ") != want {
		t.Errorf("格子得到 %v\n期望 %s", got, want)
	}
	if set.Total != 9 || set.Answered != 2 || *set.FirstUnseenOffset != 2 {
		t.Errorf("合计应为 9 题、做过 2、从第 2 项接着做：%d %d %d", set.Total, set.Answered, *set.FirstUnseenOffset)
	}
	// 给出的位置拿去取题，取到的就是那一题
	offset, limit := *set.FirstUnseenOffset, 1
	list, err := srv.ListQuestions(ctx, api.ListQuestionsRequestObject{Slug: b.slug, Params: api.ListQuestionsParams{Offset: &offset, Limit: &limit}})
	if items := list.(api.ListQuestions200JSONResponse).Items; err != nil || items[0].ExternalNo != 5 {
		t.Errorf("第 2 项应是第 5 题：%+v %v", items, err)
	}
	// 只取前几题时，停用的不占名额
	take := 3
	resp, err = srv.ListQuestionStatuses(ctx, api.ListQuestionStatusesRequestObject{Slug: b.slug, Params: api.ListQuestionStatusesParams{WithRetired: &yes, Take: &take}})
	if s := resp.(api.ListQuestionStatuses200JSONResponse); err != nil || s.Total != 3 || *s.Items[len(s.Items)-1].Offset != 2 {
		t.Errorf("前 3 题：%+v %v", s, err)
	}
	detail, err := srv.GetBank(ctx, api.GetBankRequestObject{Slug: b.slug})
	stats := detail.(api.GetBank200JSONResponse).Stats
	if s := (*stats.Sessions)[0]; err != nil || s.NoFrom != 1 || s.NoTo != 12 || s.QuestionCount != 9 || *stats.RetiredCount != 3 {
		t.Errorf("题号范围应仍是 1–12，计数 9，停用 3：%+v %v %v", s, stats.RetiredCount, err)
	}
}

// 接着做：最近做的那一题后来停用了，接到它后面下一道还在练的。
func TestResumeAfterRetiredQuestion(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "resume")
	b.attempt(t, db, 7, true, 10, `{"mode":"year","noFrom":1,"noTo":12}`)
	b.retire(t, db, "tape-robot", 3, 7, 8)
	cursor := func() *api.DrillCursor {
		t.Helper()
		resp, err := srv.GetMyResume(contextAs(t, b.me), api.GetMyResumeRequestObject{Params: api.GetMyResumeParams{Bank: &b.slug}})
		if err != nil {
			t.Fatal(err)
		}
		return resp.(api.GetMyResume200JSONResponse).Cursor
	}
	// 还在练的是 1 2 4 5 6 9 10 11 12；第 7 题之后是第 9 题，排第 5（从 0 数起）
	if c := cursor(); c == nil || c.Offset != 5 || c.Total != 9 || c.Finished {
		t.Errorf("应接到第 9 题：%+v", c)
	}
	// 停用的题也能练，但那不是「接着做」要回去的地方
	b.attempt(t, db, 3, true, 5, `{"mode":"pick","retiredItem":"tape-robot"}`)
	if c := cursor(); c == nil || c.Context.Mode != api.DrillContextModeYear {
		t.Errorf("练停用的题不该改变「继续」：%+v", c)
	}
	home, err := srv.GetMyHome(contextAs(t, b.me), api.GetMyHomeRequestObject{Params: api.GetMyHomeParams{Bank: &b.slug}})
	if err != nil {
		t.Fatal(err)
	}
	if sets := home.(api.GetMyHome200JSONResponse).OpenSets; len(sets) != 1 || sets[0].Offset != 5 {
		t.Errorf("首页没做完的应只有按年练的那一批：%+v", sets)
	}
}

// 停用速查：每样一条，带着自己做得怎样的题；照它给的出处取题，取到的就是列出来的那几题。
func TestBankCurrencyIntegration(t *testing.T) {
	db := openTestDB(t)
	srv := newIntegrationServer(db)
	b := newCurrencyBank(t, db, "guide")
	ctx := httplocale.WithLocale(contextAs(t, b.me), "ja")
	guide := func(ctx context.Context) api.GetBankCurrency200JSONResponse {
		t.Helper()
		resp, err := srv.GetBankCurrency(ctx, api.GetBankCurrencyRequestObject{Slug: b.slug})
		if err != nil {
			t.Fatal(err)
		}
		return resp.(api.GetBankCurrency200JSONResponse)
	}
	// 没有标记的题库：两个列表都是空的，题目上也没有时效
	if g := guide(ctx); len(g.Retired) != 0 || len(g.Renamed) != 0 || g.CheckedOn != nil {
		t.Errorf("没有标记时应是空的：%+v", g)
	}
	question := func(no int) api.GetQuestion200JSONResponse {
		t.Helper()
		resp, err := srv.GetQuestion(ctx, api.GetQuestionRequestObject{Id: b.questions[no]})
		if err != nil {
			t.Fatal(err)
		}
		return resp.(api.GetQuestion200JSONResponse)
	}
	if q := question(3); q.Currency != nil || q.Retired != nil {
		t.Errorf("没有标记的题不该有时效：%+v", q.Currency)
	}

	b.attempt(t, db, 3, false, 10, `{"mode":"year","noFrom":1,"noTo":12}`)
	b.retire(t, db, "tape-robot", 10, 3)
	r, err := db.Exec(`INSERT INTO currency_item (bank_id, item_key, kind, since, name, replacement, sources, checked_on, sort)
		VALUES (?, 'old-queue', 'renamed', '2024-02', '{"zh":"旧队列","ja":"旧キュー"}', '{"zh":"新队列","ja":"新キュー"}', '[{"url":"https://example.com/q","quote":"is now"}]', '2026-01-02', 2)`, b.id)
	if err != nil {
		t.Fatal(err)
	}
	item, _ := r.LastInsertId()
	if _, err := db.Exec(`INSERT INTO question_currency (question_id, item_id) VALUES (?, ?)`, b.questions[1], item); err != nil {
		t.Fatal(err)
	}

	g := guide(ctx)
	if len(g.Retired) != 1 || len(g.Renamed) != 1 || g.CheckedOn == nil {
		t.Fatalf("应有一条停用、一条改名：%+v", g)
	}
	it := g.Retired[0]
	if it.Name != "テープロボット" || it.About != "テープを運ぶ" || it.Stage != api.StageEnding || it.Replacement != nil || it.Sources[0] != "https://example.com/tape" {
		t.Errorf("停用的条目：%+v", it)
	}
	if q := it.Questions; len(q) != 2 || q[0].ExternalNo != 3 || q[0].LastCorrect == nil || *q[0].LastCorrect || q[1].ExternalNo != 10 || q[1].LastCorrect != nil {
		t.Errorf("条目里的题：%+v", it.Questions)
	}
	if n := g.Renamed[0]; n.OldName != "旧キュー" || n.NewName != "新キュー" || *n.Since != "2024-02" || n.QuestionCount != 1 {
		t.Errorf("改名的条目：%+v", n)
	}
	d, ok := drillQueryFromContext(it.Practice)
	if !ok {
		t.Fatalf("出处重建不出集合：%+v", it.Practice)
	}
	list, err := srv.ListQuestions(ctx, api.ListQuestionsRequestObject{Slug: b.slug, Params: api.ListQuestionsParams{RetiredItem: &d.RetiredItem}})
	if items := list.(api.ListQuestions200JSONResponse).Items; err != nil || len(items) != 2 || items[0].Id != it.Questions[0].Id || items[0].Retired == nil {
		t.Errorf("就练这些：%+v %v", items, err)
	}

	if q := question(3); q.Retired == nil || q.Currency == nil || len(q.Currency.Retired) != 1 || q.Currency.Retired[0].Name != "テープロボット" {
		t.Errorf("停用的题：%+v", q.Currency)
	}
	if q := question(1); q.Retired != nil || q.Currency == nil || len(q.Currency.Retired) != 0 || q.Currency.Renamed[0].NewName != "新キュー" {
		t.Errorf("改了名字的题照常：%+v", q.Currency)
	}

	// 自己收藏的照样在，标着停用
	if _, err := db.Exec(`INSERT INTO bookmark (user_id, question_id, created_at) VALUES (?, ?, UTC_TIMESTAMP()), (?, ?, UTC_TIMESTAMP())`,
		b.me, b.questions[3], b.me, b.questions[4]); err != nil {
		t.Fatal(err)
	}
	yes := true
	list, err = srv.ListQuestions(ctx, api.ListQuestionsRequestObject{Slug: b.slug, Params: api.ListQuestionsParams{Bookmarked: &yes}})
	if items := list.(api.ListQuestions200JSONResponse).Items; err != nil || len(items) != 2 || items[0].Retired == nil || items[1].Retired != nil {
		t.Errorf("收藏：%+v %v", items, err)
	}
}
