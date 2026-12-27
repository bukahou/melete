package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/bukahou/melete/backend/internal/expectedscore"
	"github.com/bukahou/melete/backend/internal/passgrade"
)

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// 客户端靠「字段在不在」区分有没有数，所以直接比对 JSON。
func TestToAPIScoreEstimate(t *testing.T) {
	zero, rate := 0, 68
	cases := []struct {
		name string
		in   expectedscore.Estimate
		want string
	}{
		{"题数不够：只有还差几道", expectedscore.Estimate{Remaining: 53}, `{"remaining":53}`},
		{"有数、两周前还没有", expectedscore.Estimate{Rate: &rate}, `{"rate":68,"remaining":0}`},
		{"0% 也是有数", expectedscore.Estimate{Rate: &zero}, `{"rate":0,"remaining":0}`},
		{"两周没有变化也要给", expectedscore.Estimate{Rate: &rate, Change: &expectedscore.Change{Days: 14}},
			`{"change":{"days":14,"points":0},"rate":68,"remaining":0}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := jsonOf(t, toAPIScoreEstimate(c.in)); got != c.want {
				t.Fatalf("得到 %s，期望 %s", got, c.want)
			}
		})
	}
}

func TestToAPIPassGradeLines(t *testing.T) {
	scale := passgrade.Scale{Pass: 72, Safety: 82, Floor: 57}
	judge := func(rate int) *passgrade.Judgement {
		j := scale.Judge(&rate, 0)
		return &j
	}
	waiting := scale.Judge(nil, 53)
	cases := []struct {
		name string
		in   *passgrade.Judgement
		next string
	}{
		{"题数不够：没有下一条线", &waiting, "null"},
		{"没过合格线", judge(68), `{"line":"pass","points":4}`},
		{"过了合格线", judge(74), `{"line":"safety","points":8}`},
		{"安全线以上", judge(85), "null"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := toAPIPassGrade(c.in)
			if got.PassRate != 72 || got.SafetyRate != 82 {
				t.Fatalf("两条线得到 %d / %d，期望 72 / 82", got.PassRate, got.SafetyRate)
			}
			if next := jsonOf(t, got.Next); next != c.next {
				t.Fatalf("下一条线得到 %s，期望 %s", next, c.next)
			}
		})
	}
	if toAPIPassGrade(nil) != nil {
		t.Fatal("题库没有及格线时应整个缺省")
	}
}
