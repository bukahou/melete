package glossary

import (
	"strings"
	"unicode"
)

// otherInitial 是既不是拉丁字母、也不是假名开头的那些归在一起的一格。
const otherInitial = "#"

// kanaRows 是五十音的行：这一行最后一个平假名（含浊音、小写）和行的名字。
var kanaRows = []struct {
	last rune
	row  string
}{{'お', "あ"}, {'ご', "か"}, {'ぞ', "さ"}, {'ど', "た"}, {'の', "な"}, {'ぽ', "は"}, {'も', "ま"}, {'よ', "や"}, {'ろ', "ら"}, {'ん', "わ"}}

// Initial 是按字母找时归在哪一格：拉丁字母开头的是那个字母，其余看读音属于五十音的哪一行。
// skip 是开头不算的词。
func (t Summary) Initial(skip []string) string {
	name := t.Slug
	for _, prefix := range skip {
		name = strings.TrimPrefix(name, prefix)
	}
	if first := firstRune(name); first < unicode.MaxASCII && unicode.IsLetter(first) {
		return string(unicode.ToUpper(first))
	}
	if t.Reading != nil {
		name = *t.Reading
	}
	first := firstRune(name)
	if first >= 'ァ' && first <= 'ヶ' { // 片假名与平假名的码位差是固定的
		first -= 'ァ' - 'ぁ'
	}
	if first >= 'ぁ' {
		for _, r := range kanaRows {
			if first <= r.last {
				return r.row
			}
		}
	}
	return otherInitial
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}
