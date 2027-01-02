package bank

import (
	"testing"

	"github.com/bukahou/melete/backend/internal/topiccover"
)

func TestParseOutline(t *testing.T) {
	o, err := ParseOutline(strp(`{
		"passScore": 720,
		"topicFamilies": [{"name": {"zh": "甲类"}, "topics": ["a", "b"]}],
		"topicTree": [{"domain": "domain-1", "groups": [{"name": "一", "topics": ["a"]}, {"name": "二", "topics": ["b", "c"]}]}],
		"topicShortNames": {"a": "A"},
		"topicCovers": {"a": {"motif": "drum", "hue": 48, "seed": 3141592653}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Families) != 1 || o.Families[0].Names["zh"] != "甲类" || len(o.Families[0].Topics) != 2 {
		t.Fatalf("大类：得到 %+v", o.Families)
	}
	if len(o.Tree) != 1 || o.Tree[0].Domain != "domain-1" || len(o.Tree[0].Topics()) != 3 {
		t.Fatalf("考纲树：得到 %+v", o.Tree)
	}
	if o.ShortNames["a"] != "A" {
		t.Fatalf("短名：得到 %+v", o.ShortNames)
	}
	if want := (topiccover.Cover{Motif: "drum", Hue: 48, Seed: 3141592653}); o.Covers["a"] != want {
		t.Fatalf("封面：得到 %+v", o.Covers)
	}

	// 导入时没有的项写成 null
	for name, meta := range map[string]*string{"nil": nil, "空串": strp(""), "全是 null": strp(`{"topicFamilies":null,"topicTree":null}`)} {
		if o, err := ParseOutline(meta); err != nil || len(o.Families)+len(o.Tree)+len(o.ShortNames) != 0 {
			t.Fatalf("%s：应是空的骨架，得到 %+v %v", name, o, err)
		}
	}
	// JSON 写坏了是数据错误，⛔ 不能当作「没有大类」悄悄画成一组
	if _, err := ParseOutline(strp(`{"topicFamilies":`)); err == nil {
		t.Fatal("坏的 JSON 应报错")
	}
}
