// Package currency 管题目的时效：哪些题要靠已经停用的东西才答得出，哪些题面用的是旧名字。
//
// 「停用的题不计数、缺省不练」的判据只有 Counted 这一处：题数、正确率、预计、抽题、复习队列都引用它，
// ⛔ 不在别的包里直接写 question.retired —— 漏掉一处，同一个页面上的两个数就会对不上。
package currency

import (
	"time"
)

// Counted 是「这道题计入题数与正确率、缺省会被练到」的 SQL 条件。question 是 question 表在那条查询里的别名。
func Counted(question string) string { return question + ".retired = 0" }

// InRetiredItem 是「这道题要靠某一样停用的东西才答得出」的 SQL 条件。占位符依次是题库 id、条目的 key。
func InRetiredItem(question string) string {
	return question + `.id IN (SELECT qc.question_id FROM question_currency qc
		JOIN currency_item ci ON ci.id = qc.item_id
		WHERE ci.bank_id = ? AND ci.item_key = ? AND ci.kind = 'retired')`
}

// Stage 是停用走到了哪一步。
type Stage string

const (
	StageClosed Stage = "closed" // 不收新客，老客还能用
	StageEnding Stage = "ending" // 定了停的日子，还没到
	StageEnded  Stage = "ended"  // 已经停了
)

// Kind 是条目的种类。
type Kind string

const (
	KindRetired    Kind = "retired"
	KindRenamed    Kind = "renamed"    // 只是改了名字
	KindSuperseded Kind = "superseded" // 旧做法还能用，官方推荐新的
)

// Item 是一条时效标记。改名的条目里 Name 是旧名、Replacement 是新名。
type Item struct {
	Key  string
	Kind Kind
	// Stage 已经按今天算过：停的日子到了就是 StageEnded。改名的条目是空串
	Stage             Stage
	ClosedOn, EndedOn *time.Time
	// Since 是改名的年月 YYYY-MM；官方没写时为空串
	Since       string
	Name        map[string]string
	About       map[string]string
	Replacement map[string]string
	ExamStatus  string
	ExamName    string
	Sources     []Source
	CheckedOn   time.Time
	// QuestionIDs 按题目列表的次序；只在取整个题库的条目时给
	QuestionIDs []int64
}

// Source 是一条依据。
type Source struct {
	URL   string `json:"url"`
	Quote string `json:"quote"`
}

// stageOn 算出某一天的阶段。标记是某次核对时写下的，停的日子会自己过去：
// 日子到了就是已停，⛔ 不等有人改数据。
func stageOn(today time.Time, stored Stage, endedOn *time.Time) Stage {
	if endedOn != nil && !today.Before(*endedOn) {
		return StageEnded
	}
	return stored
}
