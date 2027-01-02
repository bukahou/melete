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
	"time"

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
	MarkWrong  = 'x' // 最近一次答错
	MarkUnseen = '-' // 没做过
)

// Question 是一道题上次做得怎样，和它挂着的考纲域与考点。
type Question struct {
	Seen    bool
	Correct bool      // 最近一次答对；没做过时无意义
	SeenAt  time.Time // 最近一次作答的时间；没做过时是零值
	// Featured 是不是精选的题
	Featured bool
	TagIDs   []int64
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
	ShortNames map[string]string            // 考点的 value → 短名
	Covers     map[string]topiccover.Cover  // 考点的 value → 封面
	Summaries  map[string]map[string]string // 考点的 value → 一句话说明（语言 → 句子）
	// ExamWeights 是考纲域的 value → 占考试的百分之几
	ExamWeights map[string]float64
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
		return MarkUnseen
	case q.Correct:
		return markRight
	default:
		return MarkWrong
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
	Summary   map[string]string // 一句话说明（语言 → 句子）；并成的没有
	// SectionID 是所属大类在 Sections 里的 SectionID；并成的一格来自不止一个大类时为空
	SectionID string
	// Merged 表示几个零碎的考点并成的。Label 是它们共同的大类；零值表示来自不止一个大类，或和同类的大考点并排放着。
	Merged bool
	Label  Label
	// Cover 是封面；并成的那一格用里面题最多的那个考点的。配置里没有时为 nil。
	Cover *topiccover.Cover
	// Marks 每道题一个字符（见 markRight 等），次序就是题目给进来的次序，长度等于 Questions。
	// 同一道题属于几个考点时，那几格里各有一个。
	Marks string
	// FeaturedMarks 同 Marks，只有其中精选的题
	FeaturedMarks string
	// LastAt 是最近一次做这里的题的时间；没做过时是零值
	LastAt time.Time
	Tally
}

// Group 是一个大类。Rest 为真表示收零碎的那一类，没有自己的名字；
// Rest 为假而 Label 是零值，表示题库没有大类，全部考点就这一组。
type Group struct {
	// SectionID 是这个大类在一张图里的编号；里面的考点来自不止一个大类时为空
	SectionID string
	Label     Label
	Rest      bool
	Cells     []Cell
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
	// ExamWeight 是占考试的百分之几；0 表示考纲没给
	ExamWeight float64
	// Cover 是最能代表它的那个考点的封面，见 coverDomains
	Cover *topiccover.Cover
	Tally
}

// Map 是整张知识地图。
type Map struct {
	QuestionCount int // 题库一共几题
	Groups        []Group
	Basis         Basis
	// Ranked 是「先补」的次序，最多 rankedLimit 个；Weakest 是它的前 weakestLimit 个
	Ranked  []Cell
	Weakest []Cell
	// Unstarted 是一道都没做过的考点，题多的在前，最多 unstartedLimit 个；零碎的也各算各的
	Unstarted []Cell
	Domains   []Domain
	// Sections 是每个考点各自一格的分法：零碎的不并，一个大类一组，题多的在前，不属于任何大类的在最后。每组都有 SectionID
	Sections []Group

	// singles 是 Sections 里的全部格子，题多的在前；labels 是考点 → 大类的名字
	singles []Cell
	labels  map[int64]Label
}

// Build 整理一个题库的知识地图。questions 是题库的全部题目；topics / domains 是它的考点与考纲域标签。
func Build(questions []Question, topics, domains []Tag, outline Outline) Map {
	b := builder{questions: questions, byTag: map[int64][]int{}, sectionOf: map[int64]string{}}
	for i, q := range questions {
		for _, id := range q.TagIDs {
			b.byTag[id] = append(b.byTag[id], i)
		}
	}
	buckets := b.assign(topics, outline.Sections)
	m := Map{QuestionCount: len(questions), Groups: b.groups(buckets, outline), labels: map[int64]Label{}}
	for _, s := range buckets {
		if len(s.tags) == 0 {
			continue
		}
		g := Group{Label: s.label, Rest: s.unsorted && len(outline.Sections) > 0}
		for _, tag := range s.tags {
			m.labels[tag.ID] = s.label
			g.Cells = append(g.Cells, b.cell(tag, outline))
		}
		sortCells(g.Cells)
		m.Sections = append(m.Sections, b.group(g))
		m.singles = append(m.singles, g.Cells...)
	}
	sortGroups(m.Sections)
	sortCells(m.singles)
	m.Basis, m.Ranked = rankWeakest(m.Groups)
	m.Weakest = m.Ranked[:min(weakestLimit, len(m.Ranked))]
	m.Unstarted = m.pickUnstarted()
	for _, d := range domains {
		m.Domains = append(m.Domains, Domain{Tag: d, ExamWeight: outline.ExamWeights[d.Value], Tally: b.tally(d)})
	}
	slices.SortFunc(m.Domains, func(a, b Domain) int { return cmp.Compare(a.Tag.Value, b.Tag.Value) })
	b.coverDomains(m.Domains, m.singles)
	return m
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
			if c.Wrong() > 0 && c.Judged() {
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

// Judged 表示做过的题够多，正确率能说明问题了。「先补」挑哪几块、考点表的次序、考点的状态都用这一条。
func (t Tally) Judged() bool {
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
