package topicmap

import (
	"fmt"
	"strings"
	"testing"
)

func highlightNames(hs []Highlight) string {
	var out []string
	for _, h := range hs {
		out = append(out, fmt.Sprintf("%s:%s", h.Reason, h.Cell.Tags[0].Value))
	}
	return strings.Join(out, " ")
}

func cellNames(cells []Cell) string {
	var out []string
	for _, c := range cells {
		out = append(out, c.Tags[0].Value)
	}
	return strings.Join(out, " ")
}

func TestHighlights(t *testing.T) {
	cases := []struct {
		name  string
		made  []made
		limit int
		skip  []int64
		want  string
	}{
		{
			"每种原因都有：两个先补、一个快拿稳、一个没开始，剩下的名额先给先补的",
			[]made{{"弱一", 100, 50, 10}, {"弱二", 100, 50, 20}, {"弱三", 100, 50, 25}, {"快稳", 100, 50, 40}, {"拿稳", 100, 50, 50}, {"没做", 90, 0, 0}},
			5, nil, "weak:弱一 weak:弱二 weak:弱三 almost:快稳 new:没做",
		},
		{
			"留一个位置给接着做的那个考点，它自己不再出现",
			[]made{{"弱一", 100, 50, 10}, {"弱二", 100, 50, 20}, {"弱三", 100, 50, 25}, {"快稳", 100, 50, 40}, {"没做", 90, 0, 0}},
			4, []int64{1}, "weak:弱二 weak:弱三 almost:快稳 new:没做",
		},
		{
			"还没有记录：全给没开始的，题多的在前",
			[]made{{"小", 5, 0, 0}, {"大", 90, 0, 0}, {"中", 40, 0, 0}, {"次", 50, 0, 0}, {"三", 45, 0, 0}, {"末", 1, 0, 0}},
			5, nil, "new:大 new:次 new:三 new:中 new:小",
		},
		{
			"快拿稳了的界线与档位同一套：第四档；只做了几题的不算",
			[]made{{"第四档", 100, 20, 16}, {"做得少", 100, 4, 3}, {"第五档", 100, 20, 18}},
			5, nil, "almost:第四档 size:做得少 size:第五档",
		},
		{
			"全都拿稳了：还是给题最多的，⛔ 不是一片空白",
			[]made{{"甲", 20, 20, 20}, {"乙", 30, 30, 30}},
			5, nil, "size:乙 size:甲",
		},
		{
			"只有一个考点，它正好是接着做的那个",
			[]made{{"甲", 20, 5, 5}}, 4, []int64{1}, "",
		},
		{"一个考点都没有", nil, 5, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			qs, tags := bankOf(0, c.made...)
			m := Build(qs, tags, nil, Outline{})
			if got := highlightNames(m.Highlights(c.limit, c.skip...)); got != c.want {
				t.Fatalf("得到 %q，期望 %q", got, c.want)
			}
		})
	}
}

// 大图上写着它属于哪个大类；零碎的考点并进了别的格子，自己的大类照样说得出来。
func TestHighlightKnowsItsSection(t *testing.T) {
	qs, tags := bankOf(1000, made{"大", 60, 60, 60}, made{"碎", 9, 0, 0}, made{"没归类", 20, 20, 20})
	m := Build(qs, tags, nil, Outline{Sections: []Section{section("甲类", "大"), section("乙类", "碎")}})
	got := map[string]string{}
	for _, h := range m.Highlights(5) {
		got[h.Cell.Tags[0].Value] = h.Section.Names["zh"]
	}
	if got["大"] != "甲类" || got["碎"] != "乙类" || got["没归类"] != "" {
		t.Fatalf("得到 %v", got)
	}
}

// 「先补」给八个，最前面三个就是原来那三个：两处各挑一份就会互相矛盾。
func TestRankedExtendsWeakest(t *testing.T) {
	var ms []made
	for i := range 12 {
		ms = append(ms, made{fmt.Sprintf("考点%02d", i), 100, 50, 5 + i})
	}
	qs, tags := bankOf(0, ms...)
	m := Build(qs, tags, nil, Outline{})
	if len(m.Ranked) != 8 || cellNames(m.Ranked[:3]) != cellNames(m.Weakest) {
		t.Fatalf("得到 %s；前三个应当是 %s", cellNames(m.Ranked), cellNames(m.Weakest))
	}
}

func TestUnstarted(t *testing.T) {
	// 零碎的考点也各算各的：地图上并成一格是画不下，⛔ 不是它们不存在
	qs, tags := bankOf(1000, made{"大", 60, 30, 10}, made{"碎一", 9, 0, 0}, made{"碎二", 11, 0, 0}, made{"碎三", 8, 1, 0})
	if got := cellNames(Build(qs, tags, nil, Outline{}).Unstarted); got != "碎二 碎一" {
		t.Fatalf("得到 %q，期望题多的在前、做过的不算", got)
	}

	var ms []made
	for i := range 30 {
		ms = append(ms, made{fmt.Sprintf("考点%02d", i), 100 - i, 0, 0})
	}
	qs, tags = bankOf(0, ms...)
	m := Build(qs, tags, nil, Outline{})
	// 还没有记录时，「先补」那一排给的就是题最多的几个，这里接着往下列，⛔ 不把同样的几个再列一遍
	if len(m.Unstarted) != unstartedLimit || m.Unstarted[0].Tags[0].Value != "考点08" {
		t.Fatalf("得到 %s", cellNames(m.Unstarted))
	}
}
