package topicmap

import (
	"cmp"
	"fmt"
	"slices"
)

// builder 把题目按考点收成格子，再把格子按大类分组。
type builder struct {
	questions []Question
	byTag     map[int64][]int  // 标签 → 挂着它的题（questions 的下标）
	sectionOf map[int64]string // 考点 → 大类的编号，由 assign 填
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
	marks, featured := make([]byte, 0, len(indexes)), []byte{}
	for _, i := range indexes {
		c.add(b.questions[i])
		marks = append(marks, b.questions[i].mark())
		if b.questions[i].Featured {
			featured = append(featured, b.questions[i].mark())
		}
		if at := b.questions[i].SeenAt; at.After(c.LastAt) {
			c.LastAt = at
		}
	}
	c.Marks, c.FeaturedMarks = string(marks), string(featured)
	c.SectionID = b.commonSection(c.Tags)
	return c
}

// commonSection 是这几个考点共同的大类；来自不止一个大类时为空。
func (b *builder) commonSection(tags []Tag) string {
	id := b.sectionOf[tags[0].ID]
	for _, t := range tags[1:] {
		if b.sectionOf[t.ID] != id {
			return ""
		}
	}
	return id
}

func (b *builder) cell(tag Tag, outline Outline) Cell {
	c := Cell{Tags: []Tag{tag}, ShortName: outline.ShortNames[tag.Value], Summary: outline.Summaries[tag.Value]}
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
	sortGroups(groups)
	sortCells(rest)
	if len(scraps) > 0 {
		rest = append(rest, b.merged(scraps, Label{}))
	}
	if len(rest) > 0 {
		groups = append(groups, b.group(Group{Rest: true, Cells: rest}))
	}
	return groups
}

// sortGroups 题多的大类在前，收零碎的那一类在最后。
func sortGroups(groups []Group) {
	slices.SortStableFunc(groups, func(a, b Group) int {
		switch {
		case a.Rest == b.Rest:
			return cmp.Compare(size(b), size(a))
		case a.Rest:
			return 1
		default:
			return -1
		}
	})
}

// group 补上大类的编号、合计与封面。
func (b *builder) group(g Group) Group {
	tags := tagsOf(g.Cells)
	g.SectionID = b.commonSection(tags)
	g.Tally = b.tally(tags...)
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

// restSection 是不属于任何大类的那一批的编号。
const restSection = "rest"

// bucket 是一个大类与分到它名下的考点；unsorted 表示不属于任何大类的那一批。
type bucket struct {
	id       string
	label    Label
	tags     []Tag
	unsorted bool
}

// assign 把有题的考点分到各个大类，并记下每个考点归了哪个。一个考点只归第一个提到它的大类；哪个大类都没提到的单独一批，⛔ 不能漏掉。
func (b *builder) assign(topics []Tag, sections []Section) []bucket {
	byValue := make(map[string]Tag, len(topics))
	for _, t := range topics {
		if len(b.byTag[t.ID]) > 0 {
			byValue[t.Value] = t
		}
	}
	var out []bucket
	for i, s := range sections {
		one := bucket{id: fmt.Sprintf("s%d", i+1), label: s.Label}
		for _, v := range s.Topics {
			if t, ok := byValue[v]; ok {
				one.tags = append(one.tags, t)
				b.sectionOf[t.ID] = one.id
				delete(byValue, v)
			}
		}
		out = append(out, one)
	}
	left := bucket{id: restSection, unsorted: true}
	for _, t := range topics {
		if _, ok := byValue[t.Value]; ok {
			left.tags = append(left.tags, t)
			b.sectionOf[t.ID] = left.id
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

// coverDomains 给每个考纲域挑一张封面：它的题里最有代表性的那个考点的，前面的域用过的不再用。
//
// 代表性 = 这个域里考到它的题数 × 它的题有几成落在这个域里。只比题数的话，题最多的那一两个考点会把每个域都占了。
func (b *builder) coverDomains(domains []Domain, topics []Cell) {
	used := map[int64]bool{}
	for i, d := range domains {
		within := map[int]bool{}
		for _, q := range b.byTag[d.Tag.ID] {
			within[q] = true
		}
		var best *Cell
		var bestScore float64
		for j, c := range topics {
			if used[c.Tags[0].ID] || c.Cover == nil {
				continue
			}
			shared := 0
			for _, q := range b.byTag[c.Tags[0].ID] {
				if within[q] {
					shared++
				}
			}
			if score := float64(shared*shared) / float64(c.Questions); score > bestScore {
				best, bestScore = &topics[j], score
			}
		}
		if best != nil {
			used[best.Tags[0].ID] = true
			domains[i].Cover = best.Cover
		}
	}
}
