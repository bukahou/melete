package httpapi

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bukahou/melete/backend/internal/api"
	"github.com/bukahou/melete/backend/internal/study"
	"github.com/bukahou/melete/backend/internal/topiccover"
	"github.com/bukahou/melete/backend/internal/topicmap"
)

// homeBank 造一个题库：第 i 个考点的标签是 i+1，题数、做过、答对照给的；有封面的考点封面就叫它的名字。
func homeBank(topics ...[3]int) *study.TopicMap {
	var qs []topicmap.Question
	var tags []topicmap.Tag
	covers := map[string]topiccover.Cover{}
	m := &study.TopicMap{BankSlug: "demo"}
	for i, n := range topics {
		id, name := int64(i+1), fmt.Sprintf("考点%d", i+1)
		tags = append(tags, topicmap.Tag{ID: id, Value: name})
		m.Tags = append(m.Tags, study.TagRef{ID: id, Type: "topic", Value: name})
		covers[name] = topiccover.Cover{Motif: name}
		for q := range n[0] {
			qs = append(qs, topicmap.Question{Seen: q < n[1], Correct: q < n[2], TagIDs: []int64{id}})
		}
	}
	m.Map = topicmap.Build(qs, tags, nil, topicmap.Outline{
		Covers:    covers,
		Summaries: map[string]map[string]string{"考点1": {"zh": "考点1是做什么的", "ja": "考点1とは"}},
		Sections:  []topicmap.Section{{Label: topicmap.Label{Names: map[string]string{"zh": "甲类"}}, Topics: []string{"考点1", "考点2"}}},
	})
	return m
}

func topicSet(id int64) openSet {
	return openSet{context: api.DrillContext{Mode: api.DrillContextModeDomain, TagIds: &[]int64{id}}, topicID: id, offset: 3, total: 20}
}

// summary 把大图写成一行字：原因:考点>从哪批题的第几题开始
func summary(h api.Home) string {
	var out []string
	for _, x := range h.Highlights {
		name := "—"
		if x.Topic != nil {
			name = x.Topic.Name
		}
		status := ""
		if x.Context.Status != nil {
			status = "/" + string(*x.Context.Status)
		}
		out = append(out, fmt.Sprintf("%s:%s>%s%s@%d", x.Reason, name, x.Context.Mode, status, x.Offset))
	}
	return strings.Join(out, " ")
}

func TestHomeHighlights(t *testing.T) {
	// 考点1 弱、考点2 快拿稳（有错的）、考点3 快拿稳线以上、考点4 没做、考点5 弱
	m := homeBank([3]int{100, 50, 10}, [3]int{100, 50, 40}, [3]int{90, 50, 50}, [3]int{80, 0, 0}, [3]int{100, 50, 20})
	random := openSet{context: api.DrillContext{Mode: api.DrillContextModeRandom}, offset: 7, total: 65,
		last: study.PracticedSet{Topic: &study.TagRef{ID: 4}}}
	cases := []struct {
		name string
		sets []openSet
		want string
	}{
		{"没有做到一半的", nil, "weak:考点1>pick/wrong@0 weak:考点5>pick/wrong@0 almost:考点2>pick/wrong@0 new:考点4>domain@0 size:考点3>domain@0"},
		{"接着做的是一个考点：它占第一个，后面不再出现", []openSet{topicSet(1), random},
			"resume:考点1>domain@3 weak:考点5>pick/wrong@0 almost:考点2>pick/wrong@0 new:考点4>domain@0 size:考点3>domain@0"},
		{"接着做的不是一个考点：照样排第一，后面还有四个考点", []openSet{random, topicSet(1)},
			"resume:—>random@7 weak:考点1>pick/wrong@0 weak:考点5>pick/wrong@0 almost:考点2>pick/wrong@0 new:考点4>domain@0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := toAPIHome(speaking(t, "zh"), m, c.sets, practicePool{})
			if got := summary(h); got != c.want {
				t.Fatalf("得到 %s\n期望 %s", got, c.want)
			}
			if len(h.OpenSets) != len(c.sets) {
				t.Fatalf("接着做列了 %d 组，应有 %d", len(h.OpenSets), len(c.sets))
			}
		})
	}

	h := toAPIHome(speaking(t, "zh"), m, []openSet{random, topicSet(1)}, practicePool{})
	if h.Highlights[1].GroupName == nil || *h.Highlights[1].GroupName != "甲类" || h.Highlights[4].GroupName != nil {
		t.Fatalf("大类名：得到 %+v", h.Highlights)
	}
	// 说明按请求的语言给，题库没写的缺省
	if deref(h.Highlights[1].Summary) != "考点1是做什么的" || h.Highlights[2].Summary != nil {
		t.Fatalf("说明：得到 %+v", h.Highlights)
	}
	// 只练一个考点的用它的封面；随机这种用最近那道题的考点的
	if h.OpenSets[0].Cover.Motif != "考点4" || h.OpenSets[1].Cover.Motif != "考点1" {
		t.Fatalf("封面：得到 %+v、%+v", h.OpenSets[0].Cover, h.OpenSets[1].Cover)
	}
	for _, cells := range [][]api.TopicMapTopic{h.Reinforce.Topics, h.Unstarted, h.Map.Weakest.Topics} {
		for _, c := range cells {
			if c.Marks != nil {
				t.Fatal("点阵只在 map.groups 里给")
			}
		}
	}
}

// 快拿稳了、但没有错的：去做没做过的；错的没做过的都没有了就从头做。只练精选时在精选里这样挑，一道精选都没有的照旧。
func TestPracticeContext(t *testing.T) {
	all, featuredOnly := practicePool{}, practicePool{PracticePool: study.PracticePool{FeaturedOnly: true}, known: true}
	for _, c := range []struct {
		name            string
		reason          topicmap.Reason
		pool            practicePool
		marks, featured string
		want            string
		count           int
	}{
		{"有错的", topicmap.ReasonAlmost, all, "yyx-", "yy", `{"mode":"pick","status":"wrong","tagIds":[9]}`, 1},
		{"没有错的", topicmap.ReasonAlmost, all, "yyy-", "", `{"mode":"pick","status":"unseen","tagIds":[9]}`, 1},
		{"全做对了", topicmap.ReasonAlmost, all, "yyy", "", `{"mode":"domain","tagIds":[9]}`, 3},
		{"还没开始", topicmap.ReasonNew, all, "---", "-", `{"mode":"domain","tagIds":[9]}`, 3},
		{"题多", topicmap.ReasonSize, all, "yx--", "x", `{"mode":"domain","tagIds":[9]}`, 4},
		{"精选里有错的", topicmap.ReasonWeak, featuredOnly, "xxy-", "xy", `{"featuredOnly":true,"mode":"pick","status":"wrong","tagIds":[9]}`, 1},
		{"精选里没有错的", topicmap.ReasonWeak, featuredOnly, "xxy-", "y-", `{"featuredOnly":true,"mode":"pick","status":"unseen","tagIds":[9]}`, 1},
		{"精选都做对了", topicmap.ReasonWeak, featuredOnly, "xxy-", "y", `{"featuredOnly":true,"mode":"domain","tagIds":[9]}`, 1},
		{"没有精选", topicmap.ReasonWeak, featuredOnly, "xxy-", "", `{"mode":"pick","status":"wrong","tagIds":[9]}`, 2},
	} {
		picked, count := practiceContext(topicmap.Highlight{Reason: c.reason, Cell: topicmap.Cell{
			Tags: []topicmap.Tag{{ID: 9}}, Marks: c.marks, FeaturedMarks: c.featured,
		}}, c.pool)
		if got := jsonOf(t, picked); got != c.want || count != c.count {
			t.Errorf("%s：得到 %s 共 %d 题，期望 %s 共 %d 题", c.name, got, count, c.want, c.count)
		}
	}
}

// 一个考点都没有的题库：每一项都是空数组，⛔ 不是 null。
func TestHomeOfEmptyBank(t *testing.T) {
	got := jsonOf(t, toAPIHome(speaking(t, "ja"), homeBank(), nil, practicePool{}))
	want := `{"bankSlug":"demo","highlights":[],"map":{"bankSlug":"demo","domains":[],"groups":[],"weakest":{"basis":"size","topics":[]}},` +
		`"openSets":[],"reinforce":{"basis":"size","topics":[]},"unstarted":[]}`
	if got != want {
		t.Fatalf("得到 %s\n期望 %s", got, want)
	}
}

func TestAttachCovers(t *testing.T) {
	meta := `{"topicCovers":{"甲":{"motif":"drum","hue":1,"seed":2},"domain-1":{"motif":"fan","hue":1,"seed":2}}}`
	tags := []api.Tag{{Type: api.TagTypeTopic, Value: "甲"}, {Type: api.TagTypeTopic, Value: "乙"}, {Type: api.TagTypeDomain, Value: "domain-1"}}
	if err := attachCovers(tags, &meta); err != nil {
		t.Fatal(err)
	}
	if tags[0].Cover == nil || tags[0].Cover.Motif != "drum" || tags[1].Cover != nil || tags[2].Cover != nil {
		t.Fatalf("得到 %+v", tags)
	}
	if err := attachCovers(tags, nil); err != nil {
		t.Fatal(err)
	}
	broken := `{"topicCovers":`
	if attachCovers(tags, &broken) == nil {
		t.Fatal("元数据写坏了应报错")
	}
}
