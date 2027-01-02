package topicmap

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bukahou/melete/backend/internal/topiccover"
)

func TestStanding(t *testing.T) {
	cases := []struct {
		name                     string
		questions, seen, correct int
		want                     Standing
	}{
		{"没做过", 50, 0, 0, StandingUnseen},
		{"大考点做得还少：对错都说明不了什么", 50, 9, 0, StandingLearning},
		{"大考点只做几题全对，⛔ 不算拿稳", 50, 9, 9, StandingLearning},
		{"做够了而常错", 50, 10, 5, StandingWeak},
		{"第三档还要补", 100, 100, 74, StandingWeak},
		{"第四档是快拿稳了", 100, 100, 75, StandingLearning},
		{"第五档拿稳了", 100, 100, 85, StandingSteady},
		{"小考点全做过、全对", 2, 2, 2, StandingSteady},
		{"小考点全做过、错了一半", 2, 2, 1, StandingWeak},
		{"小考点做了一半，全对，但题太少", 6, 3, 3, StandingLearning},
	}
	for _, c := range cases {
		if got := (Tally{Questions: c.questions, Seen: c.seen, Correct: c.correct}).Standing(); got != c.want {
			t.Errorf("%s：得到 %s，期望 %s", c.name, got, c.want)
		}
	}
}

// 「要补」与「先补」说的是同一批：排得上「先补」又没到快拿稳的，状态就是要补。
func TestWeakStandingAgreesWithRanking(t *testing.T) {
	qs, tags := bankOf(0, made{"弱", 100, 50, 10}, made{"快稳", 100, 50, 40}, made{"拿稳", 100, 50, 48}, made{"少", 100, 5, 0})
	for _, c := range Build(qs, tags, nil, Outline{}).Ranked {
		if want := c.Level() < almostLevel; (c.Standing() == StandingWeak) != want {
			t.Errorf("%s：状态 %s，档位 %d", c.Tags[0].Value, c.Standing(), c.Level())
		}
	}
}

// 按大类分的总览：一个考点一格，⛔ 不并；有题的考点一个都不漏。地图上每一格都指得回它的大类。
func TestSections(t *testing.T) {
	qs, tags := bankOf(1000,
		made{"小一", 2, 0, 0}, made{"大一", 30, 0, 0}, made{"小二", 9, 0, 0}, made{"小三", 8, 0, 0},
		made{"大三", 200, 0, 0}, made{"碎三", 1, 0, 0}, made{"没分类", 3, 0, 0})
	m := Build(qs, tags, nil, Outline{Sections: []Section{
		section("空类", "不存在"), section("甲", "小一", "大一"), section("乙", "小二", "小三"), section("丙", "大三", "碎三"),
	}})

	var got []string
	total := 0
	for _, g := range m.Sections {
		got = append(got, fmt.Sprintf("%s:%s[%s]", g.SectionID, groupName(g), cellNames(g.Cells)))
		for _, c := range g.Cells {
			total++
			if c.SectionID != g.SectionID || c.Merged {
				t.Errorf("%s：编号 %q，该是 %q", c.Tags[0].Value, c.SectionID, g.SectionID)
			}
		}
	}
	if want := "s4:丙[大三 碎三] s2:甲[大一 小一] s3:乙[小二 小三] rest:其他[没分类]"; strings.Join(got, " ") != want {
		t.Fatalf("得到 %s\n期望 %s", strings.Join(got, " "), want)
	}
	if total != len(tags) {
		t.Fatalf("分到大类里的有 %d 个考点，题库有 %d 个", total, len(tags))
	}

	got = nil
	for _, g := range m.Groups {
		for _, c := range g.Cells {
			got = append(got, cellName(c)+"→"+c.SectionID)
		}
	}
	// 整类都零碎、合起来够一格的，指回那个大类；从几个大类凑的那一格指不到哪一个
	if want := "大三→s4 大一→s2 +乙→s3 +其他→"; strings.Join(got, " ") != want {
		t.Fatalf("地图上的格子：得到 %s\n期望 %s", strings.Join(got, " "), want)
	}
	if s := cellNames(m.Siblings(5)); s != "碎三" {
		t.Fatalf("同类的其他考点：得到 %q", s)
	}
}

func TestSectionsWithoutOutline(t *testing.T) {
	qs, tags := bankOf(0, made{"甲", 3, 0, 0}, made{"乙", 5, 0, 0})
	m := Build(qs, tags, nil, Outline{})
	if len(m.Sections) != 1 || m.Sections[0].Rest || m.Sections[0].SectionID == "" || cellNames(m.Sections[0].Cells) != "乙 甲" {
		t.Fatalf("题库没有大类：得到 %+v", m.Sections)
	}
}

// 考纲域的封面：题最多的考点处处都有，代表不了谁；前面的域用过的不再用。
func TestDomainCovers(t *testing.T) {
	const everywhere, inFirst, inSecond, second, first = 1, 2, 3, 11, 10
	var qs []Question
	add := func(n int, tags ...int64) {
		for range n {
			qs = append(qs, Question{TagIDs: tags})
		}
	}
	add(30, everywhere, first)
	add(30, everywhere, second)
	add(20, inFirst, first)
	add(2, inFirst, second)
	add(18, inSecond, second)
	topics := []Tag{{ID: everywhere, Value: "处处"}, {ID: inFirst, Value: "甲"}, {ID: inSecond, Value: "乙"}, {ID: 4, Value: "没封面"}}
	covers := map[string]topiccover.Cover{"处处": {Motif: "处处"}, "甲": {Motif: "甲"}, "乙": {Motif: "乙"}}
	domains := []Tag{{ID: second, Value: "domain-2"}, {ID: first, Value: "domain-1"}, {ID: 12, Value: "domain-3"}}
	got := Build(qs, topics, domains, Outline{Covers: covers, ExamWeights: map[string]float64{"domain-1": 30}}).Domains
	if got[0].Cover.Motif != "甲" || got[1].Cover.Motif != "乙" || got[2].Cover != nil {
		t.Fatalf("得到 %+v", got)
	}
	if got[0].ExamWeight != 30 || got[1].ExamWeight != 0 {
		t.Fatalf("占考试的比例：得到 %+v", got)
	}
}
