package topicmap

import (
	"cmp"
	"slices"
)

// Reason 说明凭什么把这个考点放上首页的大图。
type Reason string

const (
	ReasonWeak   Reason = "weak"   // 先补：见 rankWeakest，只取还没到 almostLevel 的
	ReasonAlmost Reason = "almost" // 快拿稳了：掌握档位正好是 almostLevel，且做过的题够多
	ReasonNew    Reason = "new"    // 还没开始：一道都没做过
	ReasonSize   Reason = "size"   // 前三种都没有了：题最多的
)

// almostLevel：再上一档就是拿稳了。
const almostLevel = 4

// highlightPlan 是每种原因先给几个名额，也是大图上的次序；给完还有空位的，照这个次序从剩下的里补。
var highlightPlan = []struct {
	reason Reason
	seats  int
}{{ReasonWeak, 2}, {ReasonAlmost, 1}, {ReasonNew, 1}, {ReasonSize, 0}}

// Highlight 是首页大图上轮换的一个考点。
type Highlight struct {
	Reason Reason
	// Section 是它所属的大类；零值表示题库没有大类，或它不属于任何大类
	Section Label
	Cell    Cell
}

// Highlights 挑出首页大图上轮换的考点，最多 limit 个。skip 里的考点已经另外占了位置，不再挑。
func (m Map) Highlights(limit int, skip ...int64) []Highlight {
	waiting := map[Reason][]Cell{}
	taken := map[int64]bool{}
	for _, id := range skip {
		taken[id] = true
	}
	queue := func(reason Reason, cells []Cell, wanted func(Cell) bool) {
		for _, c := range cells {
			if id := c.Tags[0].ID; !taken[id] && wanted(c) {
				taken[id] = true
				waiting[reason] = append(waiting[reason], c)
			}
		}
	}
	queue(ReasonWeak, m.Ranked, func(c Cell) bool { return m.Basis == BasisMistakes && c.Level() < almostLevel })
	queue(ReasonAlmost, m.singles, func(c Cell) bool { return c.Level() == almostLevel && c.judged() })
	queue(ReasonNew, m.singles, func(c Cell) bool { return c.Seen == 0 })
	queue(ReasonSize, m.singles, func(Cell) bool { return true })

	var out []Highlight
	take := func(reason Reason, seats int) {
		n := min(seats, len(waiting[reason]), limit-len(out))
		for _, c := range waiting[reason][:n] {
			out = append(out, Highlight{Reason: reason, Section: m.sections[c.Tags[0].ID], Cell: c})
		}
		waiting[reason] = waiting[reason][n:]
	}
	for _, p := range highlightPlan {
		take(p.reason, p.seats)
	}
	for _, p := range highlightPlan {
		take(p.reason, limit)
	}
	slices.SortStableFunc(out, func(a, b Highlight) int { return cmp.Compare(seatOrder(a.Reason), seatOrder(b.Reason)) })
	return out
}

func seatOrder(r Reason) int {
	for i, p := range highlightPlan {
		if p.reason == r {
			return i
		}
	}
	return len(highlightPlan)
}

// Topic 取一个考点自己的那一格（不并）和它所属的大类。ok 为假表示题库里没有这个考点，或它名下没有题。
func (m Map) Topic(tagID int64) (c Cell, section Label, ok bool) {
	for _, c := range m.singles {
		if c.Tags[0].ID == tagID {
			return c, m.sections[tagID], true
		}
	}
	return Cell{}, Label{}, false
}
