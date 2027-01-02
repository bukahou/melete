package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bukahou/melete/backend/internal/glossary"
	"github.com/bukahou/melete/backend/internal/httplocale"
	"github.com/bukahou/melete/backend/internal/question"
	"github.com/bukahou/melete/backend/internal/study"
	"github.com/bukahou/melete/backend/internal/topiccover"
	"github.com/bukahou/melete/backend/internal/topicmap"
)

// speaking 是带着请求语言的上下文，走真实的协商中间件。
func speaking(t *testing.T, accept string) context.Context {
	t.Helper()
	var got context.Context
	h := httplocale.NegotiateLocale("zh", "ja", "en")(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Context() }))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Accept-Language", accept)
	h.ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestToAPITopicMap(t *testing.T) {
	single := topicmap.Cell{
		Tags: []topicmap.Tag{{ID: 7, Value: "Alpha Service"}}, ShortName: "Alpha", SectionID: "s2", Marks: "yx-",
		Cover: &topiccover.Cover{Motif: "drum", Hue: 48, Seed: 5},
		Tally: topicmap.Tally{Questions: 20, Seen: 10, Correct: 6},
	}
	in := &study.TopicMap{BankSlug: "demo", Map: topicmap.Map{
		Groups: []topicmap.Group{
			{SectionID: "s2", Label: topicmap.Label{Names: map[string]string{"zh": "甲类", "ja": "甲グループ"}}, Cells: []topicmap.Cell{single}, Cover: single.Cover, Tally: single.Tally},
			{Rest: true, Cells: []topicmap.Cell{
				{Tags: []topicmap.Tag{{ID: 8}, {ID: 9}}, Merged: true, Label: topicmap.Label{Names: map[string]string{"zh": "乙类"}}, Tally: topicmap.Tally{Questions: 5}},
				{Tags: []topicmap.Tag{{ID: 3}}, Merged: true, Tally: topicmap.Tally{Questions: 2}},
			}},
		},
		Basis: topicmap.BasisMistakes, Weakest: []topicmap.Cell{single},
		Domains: []topicmap.Domain{{Tag: topicmap.Tag{ID: 1, Value: "domain-1", Names: map[string]string{"en": "First"}}, Tally: topicmap.Tally{Questions: 20, Seen: 10}}},
	}}
	// 点阵只在 groups 里给：别处再带一份只是多传
	alpha := func(marks string) string {
		return `{"cover":{"hue":48,"motif":"drum","seed":5},"level":2,"localized":true,` + marks + `"merged":false,"name":"Alpha Service","questionCount":20,"rate":60,"sectionId":"s2","seenCount":10,"shortName":"Alpha","standing":"weak","tagIds":[7],"wrongCount":4}`
	}
	got := jsonOf(t, toAPITopicMap(speaking(t, "ja"), in))
	want := `{"bankSlug":"demo","domains":[{"localized":false,"name":"First","questionCount":20,"seenCount":10,"tagId":1,"wrongCount":10}],` +
		`"groups":[{"cover":{"hue":48,"motif":"drum","seed":5},"localized":true,"name":"甲グループ","questionCount":20,"sectionId":"s2","seenCount":10,"tagIds":[7],"topicCount":1,"topics":[` + alpha(`"marks":"yx-",`) + `]},` +
		`{"localized":true,"name":"その他","questionCount":0,"seenCount":0,"tagIds":[8,9,3],"topicCount":3,"topics":[` +
		// 大类没有日文名 ⇒ 给中文并标出来；说不出大类的那一格叫「その他」
		`{"level":0,"localized":false,"marks":"","merged":true,"name":"乙类","questionCount":5,"seenCount":0,"standing":"unseen","tagIds":[8,9],"wrongCount":0},` +
		`{"level":0,"localized":true,"marks":"","merged":true,"name":"その他","questionCount":2,"seenCount":0,"standing":"unseen","tagIds":[3],"wrongCount":0}]}],` +
		`"weakest":{"basis":"mistakes","topics":[` + alpha("") + `]}}`
	if got != want {
		t.Fatalf("得到 %s\n期望 %s", got, want)
	}
}

// 没有大类的题库：那一组不带名字，⛔ 不拿「其他」充数；空的清单给 []，⛔ 不给 null。
func TestToAPITopicMapWithoutSections(t *testing.T) {
	got := jsonOf(t, toAPITopicMap(speaking(t, "zh"), &study.TopicMap{BankSlug: "demo", Map: topicmap.Map{
		Groups: []topicmap.Group{{Cells: []topicmap.Cell{{Tags: []topicmap.Tag{{ID: 1, Value: "a"}}, Tally: topicmap.Tally{Questions: 1}}}}},
		Basis:  topicmap.BasisSize,
	}}))
	want := `{"bankSlug":"demo","domains":[],"groups":[{"localized":true,"questionCount":0,"seenCount":0,"tagIds":[1],"topicCount":1,"topics":[{"level":0,"localized":true,"marks":"","merged":false,"name":"a",` +
		`"questionCount":1,"seenCount":0,"standing":"unseen","tagIds":[1],"wrongCount":0}]}],"weakest":{"basis":"size","topics":[]}}`
	if got != want {
		t.Fatalf("得到 %s\n期望 %s", got, want)
	}
}

func TestToAPIDetailTerms(t *testing.T) {
	d := &question.Detail{Terms: []question.Term{
		{ID: 1, Slug: "Alpha term", Names: map[string]string{"zh": "甲术语", "ja": "甲用語"}},
		{ID: 2, Slug: "乙用語", Names: map[string]string{"ja": "乙用語"}},
	}}
	got := jsonOf(t, toAPIDetail(d, "zh").Terms)
	if want := `[{"id":1,"localized":true,"name":"甲术语"},{"id":2,"localized":false,"name":"乙用語"}]`; got != want {
		t.Fatalf("得到 %s，期望 %s", got, want)
	}
	if got := jsonOf(t, toAPIDetail(&question.Detail{}, "zh").Terms); got != `[]` {
		t.Fatalf("没有术语应是空数组，得到 %s", got)
	}
}

func TestToAPIStatusSet(t *testing.T) {
	yes, second := true, 1
	got := jsonOf(t, toAPIStatusSet(&question.StatusSet{
		SetSummary:  question.SetSummary{Total: 2, Answered: 1, Correct: 1, Wrong: 0},
		Items:       []question.Status{{ID: 5, ExternalNo: 1, LastCorrect: &yes, Bookmarked: true}, {ID: 6, ExternalNo: 2}},
		FirstUnseen: &second,
	}, false))
	want := `{"answered":1,"correct":1,"firstUnseenOffset":1,"items":[{"bookmarked":true,"externalNo":1,"id":5,"lastCorrect":true},{"bookmarked":false,"externalNo":2,"id":6}],"total":2,"wrong":0}`
	if got != want {
		t.Fatalf("得到 %s\n期望 %s", got, want)
	}
	if got := jsonOf(t, toAPIStatusSet(&question.StatusSet{}, false).Items); got != `[]` {
		t.Fatalf("空集合应是空数组，得到 %s", got)
	}
}

// 按术语练的出处：旧客户端不认得 termId，照 tagIds 去练那个考点，所以两样都要有；给不出退路、没有题的，整个不给。
func TestTermPractice(t *testing.T) {
	d := &glossary.Detail{Summary: glossary.Summary{ID: 9}, Questions: []glossary.QuestionRef{{ID: 1}}, TopicIDs: []int64{4}}
	if got, want := jsonOf(t, termPractice(d)), `{"mode":"domain","tagIds":[4],"termId":9}`; got != want {
		t.Fatalf("得到 %s，期望 %s", got, want)
	}
	if termPractice(&glossary.Detail{Questions: d.Questions}) != nil || termPractice(&glossary.Detail{TopicIDs: d.TopicIDs}) != nil {
		t.Fatal("没有考点、或没有题时不该给")
	}
}
