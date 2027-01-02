package study

import (
	"cmp"

	"github.com/bukahou/melete/backend/internal/topicmap"
)

// compareTagStats 是考点表的次序：掌握得差的在前，一样的做得多的在前。
// 做得太少、正确率说明不了什么的排在它们后面，一道没做过的排最后、题多的在前。
//
// 「太少」的界线是 topicmap.Tally.Judged，与首页「先补这几块」同一个：两处说的「哪里弱」不会对不上。
func compareTagStats(a, b TagStat) int {
	return cmp.Or(
		cmp.Compare(a.evidence(), b.evidence()),
		cmp.Compare(a.Correct*max(b.Total, 1), b.Correct*max(a.Total, 1)), // 比正确率，⛔ 不先取整
		cmp.Compare(b.Total, a.Total),
		cmp.Compare(b.Questions, a.Questions),
		cmp.Compare(a.Value, b.Value),
	)
}

// evidence 是正确率有多少依据：0 = 够看出强弱，1 = 做得太少，2 = 一道没做过。
func (t TagStat) evidence() int {
	tally := topicmap.Tally{Questions: t.Questions, Seen: t.Total, Correct: t.Correct}
	switch {
	case tally.Judged():
		return 0
	case t.Total > 0:
		return 1
	default:
		return 2
	}
}
