package topicmap

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// 一格至少占题库的 1.5%：60 题以内的题库一题也能自成一格；要看零碎的怎么并，用 1000 题的题库（一格至少 15 题）。

// bankOf 造一个题库：每个考点名字配「题数、做过、答对」，题与题不重叠；不足 total 的部分补成没有考点的题。
type made struct {
	name                 string
	count, seen, correct int
}

func bankOf(total int, topics ...made) ([]Question, []Tag) {
	var qs []Question
	var tags []Tag
	for i, m := range topics {
		id := int64(i + 1)
		tags = append(tags, Tag{ID: id, Value: m.name})
		for n := range m.count {
			qs = append(qs, Question{Seen: n < m.seen, Correct: n < m.correct, TagIDs: []int64{id}})
		}
	}
	for len(qs) < total {
		qs = append(qs, Question{})
	}
	return qs, tags
}

func section(name string, topics ...string) Section {
	return Section{Label: Label{Names: map[string]string{"zh": name}}, Topics: topics}
}

// shape 把地图写成一行字，方便整体比：大类[考点=题数 …]，合并的格子前面带 +
func shape(m Map) string {
	var out []string
	for _, g := range m.Groups {
		var cells []string
		for _, c := range g.Cells {
			cells = append(cells, fmt.Sprintf("%s=%d", cellName(c), c.Questions))
		}
		out = append(out, groupName(g)+"["+strings.Join(cells, " ")+"]")
	}
	return strings.Join(out, " ")
}

func cellName(c Cell) string {
	if !c.Merged {
		return c.Tags[0].Value
	}
	if c.Label.Names == nil {
		return "+其他"
	}
	return "+" + c.Label.Names["zh"]
}

func groupName(g Group) string {
	switch {
	case g.Rest:
		return "其他"
	case g.Label.Names == nil:
		return g.Label.Value
	default:
		return g.Label.Names["zh"]
	}
}

func TestLevel(t *testing.T) {
	cases := []struct{ correct, seen, want int }{
		{0, 0, 0}, // 没做过
		{0, 1, 1}, {54, 100, 1},
		{55, 100, 2}, {64, 100, 2},
		{65, 100, 3}, {74, 100, 3},
		{75, 100, 4}, {84, 100, 4},
		{85, 100, 5}, {1, 1, 5},
		// 不先取整：546 / 1000 = 54.6%，四舍五入成 55 就会被错升一档
		{546, 1000, 1}, {849, 1000, 4},
	}
	for _, c := range cases {
		if got := (Tally{Questions: c.seen, Seen: c.seen, Correct: c.correct}).Level(); got != c.want {
			t.Errorf("答对 %d / 做过 %d：得到 %d 档，期望 %d", c.correct, c.seen, got, c.want)
		}
	}
}

// 做过的题太少时最高 3 档：一两道题的对错说明不了拿稳没有。本来就没几道题、又全做过的照正确率算。
func TestLevelCapsWhenTooFewSeen(t *testing.T) {
	cases := []struct {
		name                            string
		questions, seen, correct, level int
	}{
		{"大考点做 1 题对", 490, 1, 1, 3},
		{"大考点做 4 题全对", 490, 4, 4, 3},
		{"大考点做 5 题全对", 490, 5, 5, 5},
		{"大考点做 1 题错", 490, 1, 0, 1},
		{"大考点做 3 题对 2 题，本来就是 3 档", 490, 3, 2, 3},
		{"大考点做 2 题对 1 题，低的不往上抬", 490, 2, 1, 1},
		{"共 2 题都做对", 2, 2, 2, 5},
		{"共 2 题只做了 1 题，对了", 2, 1, 1, 3},
		{"共 4 题都做过、对 3 题", 4, 4, 3, 4},
		{"共 5 题做 4 题全对", 5, 4, 4, 3},
		{"还没做过", 490, 0, 0, 0},
	}
	for _, c := range cases {
		if got := (Tally{Questions: c.questions, Seen: c.seen, Correct: c.correct}).Level(); got != c.level {
			t.Errorf("%s：得到 %d 档，期望 %d", c.name, got, c.level)
		}
	}
}

func TestBuildGroupsBySection(t *testing.T) {
	qs, tags := bankOf(1000, made{"小", 20, 0, 0}, made{"大", 60, 0, 0}, made{"另", 50, 0, 0},
		made{"没有大类", 30, 0, 0}, made{"没有大类也零碎一", 9, 0, 0}, made{"没有大类也零碎二", 8, 0, 0}, made{"乙里零碎的", 3, 0, 0})
	got := shape(Build(qs, tags, nil, Outline{Sections: []Section{section("甲", "小", "大", "题库里没有的"), section("乙", "另", "乙里零碎的")}}))
	// 大类与考点都是题多的在前；不在任何大类里的考点收进「其他」，⛔ 不能消失
	if want := "甲[大=60 小=20] 乙[另=50] 其他[没有大类=30 +其他=20]"; got != want {
		t.Fatalf("得到 %s\n期望 %s", got, want)
	}
}

func TestBuildWithoutSections(t *testing.T) {
	qs, tags := bankOf(60, made{"甲", 3, 0, 0}, made{"乙", 9, 0, 0}, made{"用不到的标签", 0, 0, 0})
	m := Build(qs, tags, nil, Outline{})
	if got, want := shape(m), "[乙=9 甲=3]"; got != want || m.Groups[0].Rest {
		t.Fatalf("没有大类的题库应是不带名字的一组：得到 %s，期望 %s", got, want)
	}
	if m := Build(nil, nil, nil, Outline{}); len(m.Groups) != 0 || len(m.Weakest) != 0 {
		t.Fatalf("空题库应什么都没有，得到 %+v", m)
	}
}

func TestBuildMergesFragments(t *testing.T) {
	qs, tags := bankOf(1000,
		made{"大", 60, 0, 0}, made{"刚好够", 15, 0, 0}, made{"差一题", 14, 0, 0}, made{"碎", 2, 0, 0}, // 甲：碎的合起来 16 题，够自成一格
		made{"另", 50, 0, 0}, made{"孤", 3, 0, 0}, // 乙：碎的只有 3 题，不够
		made{"零一", 9, 0, 0}, made{"零二", 7, 0, 0}, // 丙：整类都碎，合起来 16 题
		made{"尾", 4, 0, 0}) // 丁：整类都碎，合起来也不够
	got := shape(Build(qs, tags, nil, Outline{Sections: []Section{
		section("甲", "大", "刚好够", "差一题", "碎"), section("乙", "另", "孤"), section("丙", "零一", "零二"), section("丁", "尾"),
	}}))
	if want := "甲[大=60 刚好够=15 +其他=16] 乙[另=50] 其他[+丙=16 +其他=7]"; got != want {
		t.Fatalf("得到 %s\n期望 %s", got, want)
	}
}

// 合并之后题数与做过的数不变：同一道题挂着两个零碎考点，只能数一次；每个考点恰好在一格里。
func TestMergingKeepsCounts(t *testing.T) {
	qs, tags := bankOf(1000, made{"大", 100, 40, 20}, made{"碎一", 8, 5, 2}, made{"碎二", 7, 3, 3})
	qs[100].TagIDs = append(qs[100].TagIDs, 3) // 「碎一」的第一题（做过、答对）也挂上「碎二」
	qs[0].TagIDs = append(qs[0].TagIDs, 2)     // 「大」的第一题（做过、答对）也挂上「碎一」
	m := Build(qs, tags, nil, Outline{Sections: []Section{section("甲", "大", "碎一", "碎二")}})
	if got, want := shape(m), "甲[大=100 +其他=16]"; got != want {
		t.Fatalf("得到 %s，期望 %s", got, want)
	}
	if got, want := m.Groups[0].Cells[1].Tally, (Tally{Questions: 16, Seen: 9, Correct: 6}); got != want {
		t.Fatalf("合并格：得到 %+v，期望 %+v", got, want)
	}
	var ids []int64
	for _, g := range m.Groups {
		for _, c := range g.Cells {
			for _, tag := range c.Tags {
				ids = append(ids, tag.ID)
			}
		}
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []int64{1, 2, 3}) {
		t.Fatalf("每个考点应恰好在一格里，得到 %v", ids)
	}
}

func TestShortNames(t *testing.T) {
	qs, tags := bankOf(60, made{"很长的名字", 5, 0, 0}, made{"短", 5, 0, 0})
	m := Build(qs, tags, nil, Outline{ShortNames: map[string]string{"很长的名字": "长"}})
	for _, c := range m.Groups[0].Cells {
		if want := map[string]string{"很长的名字": "长", "短": ""}[c.Tags[0].Value]; c.ShortName != want {
			t.Errorf("%s 的短名：得到 %q，期望 %q", c.Tags[0].Value, c.ShortName, want)
		}
	}
}

func TestWeakest(t *testing.T) {
	names := func(cells []Cell) string {
		var out []string
		for _, c := range cells {
			out = append(out, c.Tags[0].Value)
		}
		return strings.Join(out, " ")
	}
	cases := []struct {
		name  string
		made  []made
		basis Basis
		want  string
	}{
		{
			// 最差的两档合在一起比还错几题：「二档」58% 但错了 42 题，比「一档」40% 错 12 题更该先补
			"最差两档里按还错几题排",
			[]made{{"一档", 100, 20, 8}, {"二档", 200, 100, 58}, {"一档多", 200, 60, 20}, {"五档错得多", 400, 400, 345}},
			BasisMistakes, "二档 一档多 一档",
		},
		{
			"不满三块就往上一档补",
			[]made{{"一档", 100, 20, 8}, {"四档", 300, 200, 160}, {"三档", 100, 20, 14}, {"五档", 100, 100, 90}},
			BasisMistakes, "一档 三档 四档",
		},
		{
			"做过的太少不算数，没有错的也不列",
			[]made{{"只做了九题", 100, 9, 0}, {"十题", 100, 10, 2}, {"全对", 100, 20, 20}},
			BasisMistakes, "十题",
		},
		{
			// 小考点不要求做满十题，做过一半就算数；但一两题说明不了什么
			"考点本身很小：做过一半就算数",
			[]made{{"六题做三", 6, 3, 0}, {"六题做二", 6, 2, 0}, {"二题做二", 2, 2, 0}},
			BasisMistakes, "六题做三",
		},
		{
			"刚开始：给题最多的三块",
			[]made{{"小", 5, 0, 0}, {"大", 90, 2, 0}, {"中", 40, 0, 0}, {"次", 50, 0, 0}},
			BasisSize, "大 次 中",
		},
		{
			"做过的全对：没有要补的，也给题最多的",
			[]made{{"甲", 20, 12, 12}, {"乙", 30, 0, 0}},
			BasisSize, "乙 甲",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qs, tags := bankOf(0, c.made...)
			m := Build(qs, tags, nil, Outline{})
			if got := names(m.Weakest); m.Basis != c.basis || got != c.want {
				t.Fatalf("得到 %s：%s；期望 %s：%s", m.Basis, got, c.basis, c.want)
			}
		})
	}
}

// 合并出来的格子没有名字可说，⛔ 不当作「该先补的」。
func TestWeakestSkipsMerged(t *testing.T) {
	qs, tags := bankOf(1000, made{"大", 60, 20, 10}, made{"碎一", 9, 9, 0}, made{"碎二", 9, 9, 0})
	m := Build(qs, tags, nil, Outline{})
	if len(m.Weakest) != 1 || m.Weakest[0].Tags[0].Value != "大" {
		t.Fatalf("得到 %+v，期望只有「大」", m.Weakest)
	}
}

func TestDomains(t *testing.T) {
	qs := []Question{
		{Seen: true, Correct: true, TagIDs: []int64{1, 9}}, {TagIDs: []int64{1}}, {Seen: true, TagIDs: []int64{2}},
	}
	m := Build(qs, []Tag{{ID: 9, Value: "考点"}}, []Tag{{ID: 2, Value: "domain-2"}, {ID: 1, Value: "domain-1"}}, Outline{})
	var got []string
	for _, d := range m.Domains {
		got = append(got, fmt.Sprintf("%s %d/%d", d.Tag.Value, d.Seen, d.Questions))
	}
	if want := "domain-1 1/2, domain-2 1/1"; strings.Join(got, ", ") != want {
		t.Fatalf("得到 %v，期望 %s", got, want)
	}
}
