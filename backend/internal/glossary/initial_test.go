package glossary

import "testing"

func TestInitial(t *testing.T) {
	cases := []struct{ slug, reading, want string }{
		{"Vendor Thing", "", "T"},  // 开头不算的词去掉再看
		{"Vendorless", "", "V"},    // 只是长得像，不去
		{"lazy loading", "", "L"},  // 大小写归在一起
		{"SQL文", "えすきゅーえるぶん", "S"}, // 拉丁字母开头的按字母，⛔ 不按读音
		{"情報", "じょうほう", "さ"},       // 浊音归清音那一行
		{"バックアップ", "ばっくあっぷ", "は"},
		{"ヴァージョン", "", "#"},
		{"カナ", "", "か"}, // 没有读音：名字本身是假名
		{"ワーク", "", "わ"},
		{"業務", "", "#"}, // 没有读音的汉字
		{"3層", "", "#"},
		{"", "", "#"},
	}
	for _, c := range cases {
		s := Summary{Slug: c.slug}
		if c.reading != "" {
			s.Reading = &c.reading
		}
		if got := s.Initial([]string{"Vendor "}); got != c.want {
			t.Errorf("%q（%s）：得到 %s，期望 %s", c.slug, c.reading, got, c.want)
		}
	}
}
