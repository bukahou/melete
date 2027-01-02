package topicmap

// Standing 是一个考点目前的状态：按考点练的总览页照它筛。
type Standing string

const (
	StandingUnseen   Standing = "unseen"   // 一道都没做过
	StandingWeak     Standing = "weak"     // 要补：正确率说明得了问题，而且还没到 almostLevel
	StandingSteady   Standing = "steady"   // 拿稳了：最高一档，而且不是只做了一小部分碰巧全对
	StandingLearning Standing = "learning" // 其余：做得还少，或者快拿稳了
)

// topLevel 是最高的掌握档位。
const topLevel = len(levelFloors) + 1

// Standing 的界线与「先补」、大图上「快拿稳了」用的是同一套。题数很少的考点，全做过也算数。
func (t Tally) Standing() Standing {
	enough := t.Judged() || t.Seen == t.Questions
	switch {
	case t.Seen == 0:
		return StandingUnseen
	case enough && t.Wrong() > 0 && t.Level() < almostLevel:
		return StandingWeak
	case enough && t.Level() == topLevel:
		return StandingSteady
	default:
		return StandingLearning
	}
}

// Siblings 是与这个考点同一个大类的其他考点，题多的在前。题库里没有这个考点时为空。
func (m Map) Siblings(tagID int64) []Cell {
	for _, g := range m.Sections {
		for i, c := range g.Cells {
			if c.Tags[0].ID == tagID {
				return append(append([]Cell{}, g.Cells[:i]...), g.Cells[i+1:]...)
			}
		}
	}
	return nil
}
