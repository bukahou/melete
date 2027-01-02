package study

import (
	"slices"
	"strings"
	"testing"
)

func TestTagStatsOrder(t *testing.T) {
	stat := func(value string, questions, total, correct int) TagStat {
		return TagStat{Value: value, Questions: questions, Total: total, Correct: correct, Wrong: total - correct}
	}
	stats := []TagStat{
		stat("没做过小", 5, 0, 0),
		stat("没做过大", 50, 0, 0),
		stat("做一题就错", 100, 1, 0),
		stat("做九题全错", 100, 9, 0),
		stat("刚够十题", 100, 10, 9),
		stat("弱而做得少一点", 100, 20, 10),
		stat("弱而做得多", 100, 40, 20),
		stat("最弱", 100, 30, 10),
		stat("小考点做了一半", 6, 3, 2),
		stat("小考点差一题", 8, 3, 0),
		stat("三分之二取整前", 300, 299, 199),
		stat("全对", 100, 50, 50),
	}
	slices.SortFunc(stats, compareTagStats)
	var got []string
	for _, s := range stats {
		got = append(got, s.Value)
	}
	want := "最弱 弱而做得多 弱而做得少一点 三分之二取整前 小考点做了一半 刚够十题 全对 做九题全错 小考点差一题 做一题就错 没做过大 没做过小"
	if strings.Join(got, " ") != want {
		t.Fatalf("得到 %s\n期望 %s", strings.Join(got, " "), want)
	}
}
