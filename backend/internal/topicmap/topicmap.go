// Package topicmap 把「每道题上次做得怎样」整理成知识地图：每个考点一格，按大类分组，
// 太零碎的并成一格，给每格定掌握档位，再挑出最该先补的几块、还没开始的，和首页大图上轮换的几个。
//
// 这些都是业务规则，只在这里有一份；客户端拿到的已经是排好、分好、挑好的，只管画。
//
// 纯函数，不碰数据库；取题目与作答是 study 包的事，按语言挑名字是接口层的事。
package topicmap

import (
	"cmp"
	"slices"

	"github.com/bukahou/melete/backend/internal/topiccover"
)

const (
	// minCellPerMille：一格至少要占题库的千分之几（向上取整成题数），不够的并到别的格里。
	//
	// 按比例而不是写死一个题数：格子的面积跟着题数走，题库有大有小，同样 5 题在一个题库里是一粒灰、
	// 在另一个里是一大块。1.5% 是用实际的题库画出来量的：再小，常见的窗口宽度下就有一批格子点不准。
	minCellPerMille = 15

	// weakestLimit 最多挑几块出来先补；rankedLimit 是同一个次序多列几个时的上限。
	weakestLimit = 3
	rankedLimit  = 8
	// unstartedLimit 还没开始的最多列几个。
	unstartedLimit = 12
	// weakMinSeen：做过这么多题才谈得上「哪里弱」，几道题的正确率起伏太大。
	weakMinSeen = 10
	// weakMinSeenSmall：考点本身很小的，做过一半就算数，但也不能少于这么多题。
	weakMinSeenSmall = 3

	// levelMinSeen：做过这么多题，档位才可以高过 levelCap —— 大考点只做对一两题，说明不了拿稳没有。
	// 考点总共没有这么多题的，全部做过就算够了。
	levelMinSeen = 5
	levelCap     = 3
)

// levelFloors 是掌握档位的界线：答对的占做过的百分之几，每过一条升一档（1 档没有下限）。
var levelFloors = [...]int{55, 65, 75, 85}

// worstLevel：挑先补哪几块时，不高于这一档的放在一起比，再往上逐档补。
const worstLevel = 2

// 点阵里每道题一个字符。
const (
	markRight  = 'y' // 最近一次答对
	markWrong  = 'x' // 最近一次答错
	markUnseen = '-' // 没做过
)

// Question 是一道题上次做得怎样，和它挂着的考纲域与考点。
type Question struct {
	Seen    bool
	Correct bool // 最近一次答对；没做过时无意义
	TagIDs  []int64
}

// Label 是还没有按语言挑过的名字：Names 为空时用 Value。
type Label struct {
	Names map[string]string // 语言 → 名字
	Value string
}

// Tag 是一个考纲域或考点。
type Tag struct {
	ID    int64
	Value string
	Names map[string]string
}

// Section 是一个大类：它的名字，和归它管的考点（标签的 value；可以含题库里没有题的）。
type Section struct {
	Label  Label
	Topics []string
}

// Outline 是题库自己声明的地图骨架。每一样都可以没有。
type Outline struct {
	Sections   []Section
	ShortNames map[string]string           // 考点的 value → 短名
	Covers     map[string]topiccover.Cover // 考点的 value → 封面
}

// Tally 是一批题里做过几道、答对几道。
type Tally struct {
	Questions int
	Seen      int
	Correct   int // 最近一次答对的
}

// Wrong 是最近一次答错的题数。
func (t Tally) Wrong() int { return t.Seen - t.Correct }

// Level 是掌握档位：0 = 没做过，1（常错）到 5（拿稳了）。
//
// 做过的题太少时最高只到 levelCap，见 levelMinSeen。
//
// 用整数比较，⛔ 不先算出百分比再比：54.6% 先取整成 55 就会被错升一档。
func (t Tally) Level() int {
	if t.Seen == 0 {
		return 0
	}
	level := 1
	for _, floor := range levelFloors {
		if t.Correct*100 >= floor*t.Seen {
			level++
		}
	}
	if t.Seen < min(levelMinSeen, t.Questions) {
		return min(level, levelCap)
	}
	return level
}

func (q Question) mark() byte {
	switch {
	case !q.Seen:
		return markUnseen
	case q.Correct:
		return markRight
	default:
		return markWrong
	}
}

func (t *Tally) add(q Question) {
	t.Questions++
	if q.Seen {
		t.Seen++
		if q.Correct {
			t.Correct++
		}
	}
}

// Cell 是地图上的一格。Merged 为假时就是 Tags[0] 这一个考点。
type Cell struct {
	Tags      []Tag
	ShortName string
	// Merged 表示几个零碎的考点并成的。Label 是它们共同的大类；零值表示来自不止一个大类，或和同类的大考点并排放着。
	Merged bool
	Label  Label
	// Cover 是封面；并成的那一格用里面题最多的那个考点的。配置里没有时为 nil。
	Cover *topiccover.Cover
	// Marks 每道题一个字符（见 markRight 等），次序就是题目给进来的次序，长度等于 Questions。
	// 同一道题属于几个考点时，那几格里各有一个。
	Marks string
	Tally
}

// Group 是一个大类。Rest 为真表示收零碎的那一类，没有自己的名字；
// Rest 为假而 Label 是零值，表示题库没有大类，全部考点就这一组。
type Group struct {
	Label Label
	Rest  bool
	Cells []Cell
	// Cover 用里面题最多的那一格的
	Cover *topiccover.Cover
	// Tally 是这一类的合计，同一道题只数一次
	Tally
}

// TagIDs 是这一类里的全部考点。
func (g Group) TagIDs() []int64 {
	var out []int64
	for _, c := range g.Cells {
		for _, t := range c.Tags {
			out = append(out, t.ID)
		}
	}
	return out
}

// TopicCount 是这一类里有几个考点（并成一格的各算各的）。
func (g Group) TopicCount() int { return len(g.TagIDs()) }

// Basis 说明凭什么挑出那几块。
type Basis string

const (
	BasisMistakes Basis = "mistakes" // 做过的里面掌握得最差、错得最多的
	BasisSize     Basis = "size"     // 看不出哪里弱：题最多的
)

// Domain 是一个考纲域做了多少。
type Domain struct {
	Tag Tag
	Tally
}

// Map 是整张知识地图。
type Map struct {
	Groups []Group
	Basis  Basis
	// Ranked 是「先补」的次序，最多 rankedLimit 个；Weakest 是它的前 weakestLimit 个
	Ranked  []Cell
	Weakest []Cell
	// Unstarted 是一道都没做过的考点，题多的在前，最多 unstartedLimit 个；零碎的也各算各的
	Unstarted []Cell
	Domains   []Domain

	// singles 是每个考点各自一格（不并），题多的在前；sections 是考点 → 大类
	singles  []Cell
	sections map[int64]Label
}

// Build 整理一个题库的知识地图。questions 是题库的全部题目；topics / domains 是它的考点与考纲域标签。
func Build(questions []Question, topics, domains []Tag, outline Outline) Map {
	b := builder{questions: questions, byTag: map[int64][]int{}}
	for i, q := range questions {
		for _, id := range q.TagIDs {
			b.byTag[id] = append(b.byTag[id], i)
		}
	}
	buckets := b.assign(topics, outline.Sections)
	m := Map{Groups: b.groups(buckets, outline), sections: map[int64]Label{}}
	for _, s := range buckets {
		for _, tag := range s.tags {
			m.sections[tag.ID] = s.label
			m.singles = append(m.singles, b.cell(tag, outline))
		}
	}
	sortCells(m.singles)
	m.Basis, m.Ranked = rankWeakest(m.Groups)
	m.Weakest = m.Ranked[:min(weakestLimit, len(m.Ranked))]
	m.Unstarted = m.pickUnstarted()
	for _, d := range domains {
		m.Domains = append(m.Domains, Domain{Tag: d, Tally: b.tally(d)})
	}
	slices.SortFunc(m.Domains, func(a, b Domain) int { return cmp.Compare(a.Tag.Value, b.Tag.Value) })
	return m
}

type builder struct {
	questions []Question
	byTag     map[int64][]int // 标签 → 挂着它的题（questions 的下标）
}

// tally 统计挂着其中任意一个标签的题。同一道题只数一次 —— 与客户端拿这几个标签去取题（并集）得到的是同一批。
func (b *builder) tally(tags ...Tag) Tally {
	var t Tally
	for _, i := range b.union(tags) {
		t.add(b.questions[i])
	}
	return t
}

// union 是挂着其中任意一个标签的题（questions 的下标），照题目给进来的次序。
func (b *builder) union(tags []Tag) []int {
	if len(tags) == 1 {
		return b.byTag[tags[0].ID]
	}
	var out []int
	for _, tag := range tags {
		out = append(out, b.byTag[tag.ID]...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (b *builder) fill(c Cell) Cell {
	indexes := b.union(c.Tags)
	marks := make([]byte, 0, len(indexes))
	for _, i := range indexes {
		c.add(b.questions[i])
		marks = append(marks, b.questions[i].mark())
	}
	c.Marks = string(marks)
	return c
}

func (b *builder) cell(tag Tag, outline Outline) Cell {
	c := Cell{Tags: []Tag{tag}, ShortName: outline.ShortNames[tag.Value]}
	if cover, ok := outline.Covers[tag.Value]; ok {
		c.Cover = &cover
	}
	return b.fill(c)
}

// merged 把几个零碎的考点并成一格。small 是它们各自的格子。
func (b *builder) merged(small []Cell, label Label) Cell {
	c := Cell{Merged: true, Label: label}
	for _, s := range small {
		c.Tags = append(c.Tags, s.Tags...)
	}
	bySize := slices.Clone(small)
	sortCells(bySize)
	c.Cover = bySize[0].Cover
	return b.fill(c)
}

// groups 把考点分到大类里，零碎的按下面的次序并：
//
//	同类里有够大的考点，零碎的合起来也够一格 → 那一类里多一格
//	整类都零碎，合起来够一格                 → 「其他」类里的一格，名字是那个大类
//	都不够                                   → 「其他」类里的最后一格
func (b *builder) groups(buckets []bucket, outline Outline) []Group {
	minCell := (len(b.questions)*minCellPerMille + 999) / 1000

	var groups []Group
	var rest []Cell
	var scraps []Cell
	for _, s := range buckets {
		stray := s.unsorted && len(outline.Sections) > 0 // 别的考点都有大类，唯独它们没有
		var cells, small []Cell
		for _, tag := range s.tags {
			if c := b.cell(tag, outline); c.Questions >= minCell {
				cells = append(cells, c)
			} else {
				small = append(small, c)
			}
		}
		sortCells(cells)
		enough := !stray && b.tally(tagsOf(small)...).Questions >= minCell
		switch {
		case len(small) == 0:
		case enough && len(cells) > 0:
			cells = append(cells, b.merged(small, Label{}))
		case enough && !s.unsorted:
			rest = append(rest, b.merged(small, s.label))
		default:
			scraps = append(scraps, small...)
		}
		switch {
		case len(cells) == 0:
		case stray:
			rest = append(rest, cells...)
		default:
			groups = append(groups, b.group(Group{Label: s.label, Cells: cells}))
		}
	}
	slices.SortStableFunc(groups, func(a, b Group) int { return cmp.Compare(size(b), size(a)) })
	sortCells(rest)
	if len(scraps) > 0 {
		rest = append(rest, b.merged(scraps, Label{}))
	}
	if len(rest) > 0 {
		groups = append(groups, b.group(Group{Rest: true, Cells: rest}))
	}
	return groups
}

// group 补上大类的合计与封面。
func (b *builder) group(g Group) Group {
	g.Tally = b.tally(tagsOf(g.Cells)...)
	g.Cover = g.Cells[0].Cover
	return g
}

func tagsOf(cells []Cell) []Tag {
	var out []Tag
	for _, c := range cells {
		out = append(out, c.Tags...)
	}
	return out
}

// bucket 是一个大类与分到它名下的考点；unsorted 表示不属于任何大类的那一批。
type bucket struct {
	label    Label
	tags     []Tag
	unsorted bool
}

// assign 把有题的考点分到各个大类。一个考点只归第一个提到它的大类；哪个大类都没提到的单独一批，⛔ 不能漏掉。
func (b *builder) assign(topics []Tag, sections []Section) []bucket {
	byValue := make(map[string]Tag, len(topics))
	for _, t := range topics {
		if len(b.byTag[t.ID]) > 0 {
			byValue[t.Value] = t
		}
	}
	var out []bucket
	for _, s := range sections {
		one := bucket{label: s.Label}
		for _, v := range s.Topics {
			if t, ok := byValue[v]; ok {
				one.tags = append(one.tags, t)
				delete(byValue, v)
			}
		}
		out = append(out, one)
	}
	left := bucket{unsorted: true}
	for _, t := range topics {
		if _, ok := byValue[t.Value]; ok {
			left.tags = append(left.tags, t)
		}
	}
	return append(out, left)
}

func size(g Group) int {
	n := 0
	for _, c := range g.Cells {
		n += c.Questions
	}
	return n
}

// sortCells 题多的在前；一样多的按名字，次序才不会每次请求都变。
func sortCells(cells []Cell) {
	slices.SortFunc(cells, func(a, b Cell) int {
		return cmp.Or(cmp.Compare(b.Questions, a.Questions), cmp.Compare(a.Tags[0].Value, b.Tags[0].Value))
	})
}

// rankWeakest 排出最该先补的几块：最差的两档放在一起，还错得多的在前；不够再往上逐档补。
// 做过的题太少的、没有错的都不算。一块都挑不出来时改给题最多的几块。
//
// 并出来的格子不参加：「先补其他」等于没说。
func rankWeakest(groups []Group) (Basis, []Cell) {
	var all, weak []Cell
	for _, g := range groups {
		for _, c := range g.Cells {
			if c.Merged {
				continue
			}
			all = append(all, c)
			if c.Wrong() > 0 && c.judged() {
				weak = append(weak, c)
			}
		}
	}
	if len(weak) == 0 {
		sortCells(all)
		return BasisSize, all[:min(rankedLimit, len(all))]
	}
	sortCells(weak)
	slices.SortStableFunc(weak, func(a, b Cell) int {
		return cmp.Or(
			cmp.Compare(max(a.Level(), worstLevel), max(b.Level(), worstLevel)),
			cmp.Compare(b.Wrong(), a.Wrong()))
	})
	return BasisMistakes, weak[:min(rankedLimit, len(weak))]
}

// judged 表示做过的题够多，正确率能说明问题了。
func (t Tally) judged() bool {
	return t.Seen >= min(weakMinSeen, max(weakMinSeenSmall, (t.Questions+1)/2))
}

// pickUnstarted 列出一道都没做过的考点。「先补」那一排给的是题最多的几个时，从它们后面接着列。
func (m Map) pickUnstarted() []Cell {
	listed := map[int64]bool{}
	if m.Basis == BasisSize {
		for _, c := range m.Ranked {
			listed[c.Tags[0].ID] = true
		}
	}
	var out []Cell
	for _, c := range m.singles {
		if c.Seen == 0 && !listed[c.Tags[0].ID] && len(out) < unstartedLimit {
			out = append(out, c)
		}
	}
	return out
}
