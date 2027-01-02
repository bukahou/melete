package topicmap

import (
	"strings"
	"testing"

	"github.com/bukahou/melete/backend/internal/topiccover"
)

func marksOf(m Map) string {
	var out []string
	for _, g := range m.Groups {
		for _, c := range g.Cells {
			out = append(out, cellName(c)+"="+c.Marks)
		}
	}
	return strings.Join(out, " ")
}

// 一格里每道题一个字符，次序就是题目给进来的次序。
func TestMarksFollowQuestionOrder(t *testing.T) {
	qs := []Question{
		{TagIDs: []int64{1}},
		{Seen: true, TagIDs: []int64{1, 2}},
		{Seen: true, Correct: true, TagIDs: []int64{2}},
		{Seen: true, Correct: true, TagIDs: []int64{1}},
	}
	m := Build(qs, []Tag{{ID: 1, Value: "甲"}, {ID: 2, Value: "乙"}}, nil, Outline{})
	// 第二道题同时挂着两个考点，两格里各有一个
	if got, want := marksOf(m), "甲=-xy 乙=xy"; got != want {
		t.Fatalf("得到 %q，期望 %q", got, want)
	}
}

// 并成一格的：同一道题只出现一次，仍按题目的次序，⛔ 不是先排完一个考点再排下一个。
func TestMarksOfMergedCell(t *testing.T) {
	qs, tags := bankOf(1000, made{"大", 60, 0, 0})
	tags = append(tags, Tag{ID: 8, Value: "碎一"}, Tag{ID: 9, Value: "碎二"})
	qs[100] = Question{Seen: true, TagIDs: []int64{9}}
	qs[101] = Question{Seen: true, Correct: true, TagIDs: []int64{8, 9}}
	qs[102] = Question{TagIDs: []int64{8}}
	rest := Build(qs, tags, nil, Outline{}).Groups[1].Cells[0]
	if !rest.Merged || rest.Marks != "xy-" {
		t.Fatalf("得到 %q（并格 %v），期望 xy-", rest.Marks, rest.Merged)
	}
}

// 点阵的点数必须等于题数，对错的个数必须等于统计出来的数 —— 两处数字并排显示，对不上就是错的。
func TestMarksAgreeWithTally(t *testing.T) {
	qs, tags := bankOf(1000, made{"甲", 300, 120, 80}, made{"乙", 40, 40, 1}, made{"碎一", 9, 5, 2}, made{"碎二", 8, 8, 8})
	for i := range 20 { // 让两个考点有共同的题
		qs[i].TagIDs = append(qs[i].TagIDs, 2)
	}
	m := Build(qs, tags, nil, Outline{})
	cells := 0
	for _, g := range m.Groups {
		for _, c := range g.Cells {
			cells++
			right, wrong := strings.Count(c.Marks, "y"), strings.Count(c.Marks, "x")
			if len(c.Marks) != c.Questions || right != c.Correct || wrong != c.Wrong() {
				t.Errorf("%s：点阵 %d 点（对 %d 错 %d），统计 %d 题（对 %d 错 %d）", cellName(c), len(c.Marks), right, wrong, c.Questions, c.Correct, c.Wrong())
			}
		}
	}
	if cells != 3 {
		t.Fatalf("应当有三格，得到 %d", cells)
	}
}

func TestCovers(t *testing.T) {
	outline := Outline{
		Sections: []Section{section("类", "大", "碎一", "碎二", "碎三")},
		Covers:   map[string]topiccover.Cover{"大": {Motif: "a", Hue: 1, Seed: 2}, "碎一": {Motif: "b"}, "碎二": {Motif: "c"}},
	}
	qs, tags := bankOf(1000, made{"大", 60, 0, 0}, made{"碎一", 5, 0, 0}, made{"碎二", 8, 0, 0}, made{"碎三", 4, 0, 0}, made{"没有封面", 70, 0, 0})
	m := Build(qs, tags, nil, outline)
	covers := map[string]string{}
	for _, g := range m.Groups {
		for _, c := range g.Cells {
			covers[cellName(c)] = "无"
			if c.Cover != nil {
				covers[cellName(c)] = c.Cover.Motif
			}
		}
	}
	// 并成的那一格用里面题最多的那个考点的封面；配置里没有的就是没有，⛔ 不编一个
	if covers["大"] != "a" || covers["+其他"] != "c" || covers["没有封面"] != "无" {
		t.Fatalf("得到 %v", covers)
	}
	if g := m.Groups[0]; g.Cover == nil || g.Cover.Motif != "a" {
		t.Fatalf("大类用里面题最多的那一格的封面，得到 %+v", g.Cover)
	}
}

// 大类的合计：同一道题挂着类里的几个考点也只数一次。
func TestGroupTotals(t *testing.T) {
	qs, tags := bankOf(1000, made{"大", 60, 10, 5}, made{"碎一", 10, 4, 4}, made{"碎二", 10, 0, 0})
	qs[0].TagIDs = append(qs[0].TagIDs, 2)
	g := Build(qs, tags, nil, Outline{Sections: []Section{section("类", "大", "碎一", "碎二")}}).Groups[0]
	if g.TopicCount() != 3 || g.Questions != 80 || g.Seen != 14 || g.Correct != 9 {
		t.Fatalf("得到 %d 个考点、%+v", g.TopicCount(), g.Tally)
	}
	if got := len(g.TagIDs()); got != 3 {
		t.Fatalf("大类里的考点标签应有 3 个，得到 %d", got)
	}
}
