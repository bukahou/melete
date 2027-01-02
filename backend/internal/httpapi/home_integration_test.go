package httpapi

import (
	"fmt"
	"testing"
	"time"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/userid"
)

// 「接着做」从作答记录里找：最近的在前、做完的不列、同一批题只列一次、别人的和别的题库的不算。
func TestHomeOpenSetsIntegration(t *testing.T) {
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
	newBank := func(name string, n int) (slug string, id int64, qs []int64) {
		slug = fmt.Sprintf("t-home-%s-%d", name, stamp)
		id = exec(`INSERT INTO bank (slug, name, locale, kind, visibility, meta) VALUES (?, ?, 'zh', 'cert', 'public', '{"topicCovers":{"甲":{"motif":"drum","hue":48,"seed":1}}}')`, slug, slug)
		for i := range n {
			qs = append(qs, exec(`INSERT INTO question (bank_id, external_no, stem, kind, pick_count) VALUES (?, ?, '题干', 'single', 1)`, id, i+1))
		}
		return slug, id, qs
	}
	slug, bankID, qs := newBank("a", 10)
	_, otherID, others := newBank("b", 3)
	tag := func(typ, value string, questions ...int64) int64 {
		id := exec(`INSERT INTO tag (bank_id, type, value) VALUES (?, ?, ?)`, bankID, typ, value)
		for _, q := range questions {
			exec(`INSERT INTO question_tag (question_id, tag_id) VALUES (?, ?)`, q, id)
		}
		return id
	}
	first, second := tag("topic", "甲", qs[0:6]...), tag("topic", "乙", qs[6:10]...)
	term := exec(`INSERT INTO term (bank_id, slug, names, definition, category) VALUES (?, 'T', '{"zh":"术语甲"}', '{}', 'X')`, bankID)
	foreign := exec(`INSERT INTO term (bank_id, slug, names, definition, category) VALUES (?, 'F', '{"zh":"别处的术语"}', '{}', 'X')`, otherID)
	for _, id := range []int64{term, foreign} {
		for _, q := range qs[0:3] {
			exec(`INSERT INTO term_question (term_id, question_id) VALUES (?, ?)`, id, q)
		}
	}
	newUser := func(name string) userid.UserID {
		raw, _ := userid.New()
		exec(`INSERT INTO users (id, username, status, created_at, updated_at) VALUES (?, ?, 1, UTC_TIMESTAMP(), UTC_TIMESTAMP())`, userid.UserID(raw), fmt.Sprintf("t-home-%s-%d", name, stamp))
		return userid.UserID(raw)
	}
	me, someone := newUser("me"), newUser("other")
	t.Cleanup(func() {
		for _, id := range []userid.UserID{me, someone} {
			_, _ = db.Exec(`DELETE FROM attempt WHERE user_id = ?`, id)
			_, _ = db.Exec(`DELETE FROM users WHERE id = ?`, id)
		}
		for _, id := range []int64{bankID, otherID} {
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
	attempt(me, qs[0], false, fmt.Sprintf(`{"mode":"tag","tagId":%d}`, first))                      // 同一批题的旧写法，下面还有新写法
	attempt(me, qs[9], true, fmt.Sprintf(`{"mode":"domain","tagIds":[%d]}`, second))                // 做到最后一题了
	attempt(me, qs[1], true, `{"mode":"year","noFrom":1,"noTo":5}`)                                 // 接着第 3 题
	attempt(me, qs[2], false, fmt.Sprintf(`{"mode":"pick","status":"wrong","tagIds":[%d]}`, first)) // 会缩短的：还错着两题
	attempt(me, qs[0], false, fmt.Sprintf(`{"mode":"domain","tagIds":[%d],"termId":%d}`, first, term))
	attempt(me, qs[0], false, fmt.Sprintf(`{"mode":"domain","tagIds":[%d],"termId":%d}`, first, foreign))
	attempt(me, qs[7], true, `{"mode":"random","seed":5,"count":0}`) // 重建不出来
	attempt(me, qs[3], true, fmt.Sprintf(`{"mode":"domain","tagIds":[%d]}`, first))
	attempt(someone, qs[0], true, `{"mode":"year","noFrom":1,"noTo":9}`)
	attempt(me, others[0], true, `{"mode":"year","noFrom":1,"noTo":3}`) // 别的题库

	srv := newIntegrationServer(db)
	resp, err := srv.GetMyHome(contextAs(t, me), api.GetMyHomeRequestObject{Params: api.GetMyHomeParams{Bank: &slug}})
	if err != nil {
		t.Fatal(err)
	}
	home := api.Home(resp.(api.GetMyHome200JSONResponse))
	var got []string
	for _, s := range home.OpenSets {
		line := fmt.Sprintf("%s %d/%d", s.Context.Mode, s.Offset, s.Total)
		for _, tg := range s.Tags {
			line += " " + tg.Value
		}
		if s.TermName != nil {
			line += " 「" + *s.TermName + "」"
		}
		if s.Cover != nil {
			line += " " + s.Cover.Motif
		}
		got = append(got, line)
	}
	want := []string{
		"domain 4/6 甲 drum",
		"domain 1/3 甲 drum", // 别的题库的术语：⛔ 名字不给出来
		"domain 1/3 甲 「术语甲」 drum",
		"pick 0/2 甲 drum",
		"year 2/5 drum",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("得到 %q\n期望 %q", got, want)
	}
	if h := home.Highlights[0]; h.Reason != api.HighlightResume || h.Topic == nil || h.Topic.Name != "甲" || h.Offset != 4 {
		t.Fatalf("大图第一项：得到 %+v", h)
	}
}
