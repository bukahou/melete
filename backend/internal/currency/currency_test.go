package currency

import (
	"testing"
	"time"
)

// 标记写下之后日子会自己过去：到了停的那天就是已停，不用有人去改数据。
func TestStageOn(t *testing.T) {
	day := func(s string) *time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return &d
	}
	noon := time.Date(2031, 3, 5, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		stored Stage
		ended  *time.Time
		want   Stage
	}{
		"不收新客，没定停的日子":  {StageClosed, nil, StageClosed},
		"停的日子还没到":      {StageEnding, day("2031-03-06"), StageEnding},
		"今天就是停的日子":     {StageEnding, day("2031-03-05"), StageEnded},
		"停的日子过了":       {StageEnding, day("2031-03-04"), StageEnded},
		"已停而官方没写哪天":    {StageEnded, nil, StageEnded},
		"改名的条目没有阶段这一说": {"", nil, ""},
	}
	for name, c := range cases {
		if got := stageOn(noon, c.stored, c.ended); got != c.want {
			t.Errorf("%s：得到 %q，期望 %q", name, got, c.want)
		}
	}
}
