package bank

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/bukahou/melete/backend/internal/topiccover"
)

// Outline 是 bank.meta 里与「考点怎么分组、怎么称呼、封面长什么样」有关的几项。
type Outline struct {
	// Families 是考点的大类，与考纲域无关。
	Families []TopicFamily `json:"topicFamilies"`
	// Tree 是考纲域 › 分组 › 考点的树；考点横跨多个考纲域的题库构不成树，就没有。
	Tree []TreeDomain `json:"topicTree"`
	// ShortNames 是考点的短名（考点标签的 value → 短名），地方不够时用；只有名字长的才有。
	ShortNames map[string]string `json:"topicShortNames"`
	// Covers 是考点的封面（考点标签的 value → 封面）。没有的由客户端用通用画法。
	Covers map[string]topiccover.Cover `json:"topicCovers"`
	// Summaries 是考点的一句话说明（考点标签的 value → 语言 → 句子）。
	Summaries map[string]map[string]string `json:"topicSummaries"`
	// TermIndexSkip 是用语集按字母找时不算的开头（如厂商名）。
	TermIndexSkip []string `json:"termIndexSkip"`
	// TagTypes 是各种标签的说明；这里只用考纲域占考试的百分之几（键是去掉类型前缀的标签 value）。
	TagTypes map[string]struct {
		Weights map[string]float64 `json:"weights"`
	} `json:"tagTypes"`
}

// ExamWeight 是一个考纲域占考试的百分之几。考纲没给时 ok 为假。
func (o Outline) ExamWeight(domain string) (weight float64, ok bool) {
	weight, ok = o.TagTypes["domain"].Weights[strings.TrimPrefix(domain, "domain-")]
	return weight, ok
}

// TopicFamily 是一个大类：各语言的名字，和归它管的考点（标签的 value）。
type TopicFamily struct {
	Names  map[string]string `json:"name"`
	Topics []string          `json:"topics"`
}

// TreeDomain 是考纲树的一个考纲域（标签的 value）。
type TreeDomain struct {
	Domain string `json:"domain"`
	Groups []struct {
		Topics []string `json:"topics"`
	} `json:"groups"`
}

// Topics 是这个考纲域下的全部考点。
func (d TreeDomain) Topics() []string {
	var out []string
	for _, g := range d.Groups {
		out = append(out, g.Topics...)
	}
	return out
}

// ParseOutline 从 meta 列取出考点的分组。meta 为空等于没有分组；
// JSON 写坏了是数据错误，返回错误，⛔ 不当作「没有大类」悄悄画成一组。
func ParseOutline(meta *string) (Outline, error) {
	var o Outline
	if meta == nil || *meta == "" {
		return o, nil
	}
	if err := json.Unmarshal([]byte(*meta), &o); err != nil {
		return Outline{}, fmt.Errorf("解析题库元数据里的考点分组: %w", err)
	}
	return o, nil
}
