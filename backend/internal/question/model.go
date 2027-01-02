package question

import "github.com/bukahou/melete/backend/internal/userid"

import "fmt"

// Summary 是列表页用的题目摘要。
type Summary struct {
	ID         int64  `db:"id"`
	ExternalNo int    `db:"external_no"`
	Stem       string `db:"stem"`
	Kind       string `db:"kind"`
	PickCount  int    `db:"pick_count"`
	// Contested 表示题库标注答案与社区投票不一致。
	// 这不是边缘情况：884 道有对照数据的题里占 38%。
	Contested bool `db:"contested"`
	Enriched  bool `db:"enriched"`
	// LastCorrect 是该账号对这题【最近一次】作答的对错；没做过 / 未认证为 nil。
	// P9 4.3 的题目列表用它打 ✓ / ✕（参照 it-pass 的絞り込み列表）。
	LastCorrect *bool `db:"last_correct"`
	// Bookmarked 是该账号是否收藏了这题（P9 #20）；未认证为 false。
	Bookmarked bool `db:"bookmarked"`
	// Localized 说明 Stem 是不是请求语言的译文。
	//
	// ⭐ false = 没有该语言的译文，上面给的是【源语言】原文。
	// 界面必须把这件事显示出来（「本题暂无日文版」），⛔ 不静默回退 ——
	// 与「答案主张并列展示」同一条哲学：把状况摆出来，不替学习者下结论。
	// ⚠️ 请求源语言本身时也是 false（那本来就不是译文），界面据此不必标注：
	//    判断标注与否用「请求的 locale ≠ 题库源语言 且 !Localized」。
	Localized bool `db:"localized"`
	// Retired：停用的题（见 currency 包）
	Retired bool `db:"retired"`
	// TagIDs 是这题的考纲域与考点标签（P9 #44）：列表据此写「这题考什么」、按考纲域分段。
	// 顺序：考纲域在前，考点按权重（主 2 / 次 1）从高到低、同权按值；⛔ 不含 concept（全局概念不是题库的轴）。
	// 列表查询之后一次 IN 查询补上（ListQuestions），⛔ 不逐题查；没有标签时是空切片，⛔ 不是 nil。
	TagIDs []int64 `db:"-"`
}

// Choice 是一个选项。
type Choice struct {
	Label string `db:"label"`
	Body  string `db:"body"`
	// Localized 同 Summary.Localized —— 选项的译文可能与题干不同步
	// （比如译文只补了题干），所以各自带各自的标记。
	Localized bool `db:"localized"`
	// Explanation 是这个选项为什么对、为什么错的点评（对错由 Claim 决定，这里只有原因）；
	// 按请求语言挑好的一份，还没有点评时为 nil。
	Explanation *PickedText `db:"-"`
}

// PickedText 是从同一段内容的多个版本（多来源 × 多语言）里挑出来显示的那一份：
// 选项点评、题目解析都用它，挑选规则见 pickVersion。
type PickedText struct {
	Source string
	Locale string
	Body   string
	// Localized：Body 是否为请求的语言。没有请求语言的版本时回退到别的语言，
	// 此时为 false，界面要标出来。请求没有指定语言时为 true（无所谓回退）。
	Localized bool
}

// Claim 是一条**带来源的答案主张**。
//
// 这是本项目最核心的设计判断：答案不是 question 上的一个字段，
// 而是一组各有出处的主张。题库说 A、98% 的社区说 B、AI 判 B 并给出理由 ——
// 并列呈现这个分歧，本身就是最好的学习材料。
// 任何把它压平成单一 correct_answer 的改动，都是在删掉这个项目的核心价值。
type Claim struct {
	Source     string  `db:"source"`
	Answer     string  `db:"answer"`
	Confidence *int    `db:"confidence"`
	Rationale  *string `db:"rationale"`
	Meta       RawJSON `db:"meta"`
	// RationaleLocale 是 Rationale 实际的语言：有请求语言的译文时是请求的语言，否则是题库语言
	// （原文与题干、选项同一约定，语言 = bank.locale）。没有 Rationale 时为空串。
	RationaleLocale string `db:"rationale_locale"`
	// RationaleLocalized 语义同 PickedText.Localized。没有 Rationale 时为 false。
	RationaleLocalized bool `db:"-"`
}

// RawJSON 承载数据库里的 JSON 列。
//
// 不直接用 json.RawMessage：database/sql 的类型断言是**精确匹配 *[]byte**，
// *json.RawMessage 虽然底层同为 []byte 也不被接受，扫到 NULL 会报
// "unsupported Scan, storing driver.Value type <nil>"。实现 sql.Scanner 兜住。
type RawJSON []byte

func (r *RawJSON) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*r = nil
	case []byte:
		*r = append((*r)[:0], v...)
	case string:
		*r = []byte(v)
	default:
		return fmt.Errorf("RawJSON: 无法从 %T 扫描", src)
	}
	return nil
}

// Explanation 是面向学习者的完整解析，与 Claim.Rationale 职责不同：
// Rationale 论证「为什么选它」，绑定到某条主张；Explanation 绑定到题目本身。
type Explanation struct {
	Source string `db:"source"`
	Locale string `db:"locale"`
	Body   string `db:"body"`
}

// Tag 采用通用 (type, value) 结构，不硬编码任何题库特有的分类体系。
type Tag struct {
	ID    int64   `db:"id"`
	Type  string  `db:"type"`
	Value string  `db:"value"`
	I18n  *string `db:"i18n"`
}

// Reference 是判对错用的参考答案。
//
// 优先级 ai_verdict > community_vote > bank_label：AI 是唯一看过全部信息
// 并给出理由的来源；题库标注 38% 与社区投票不一致，是最不可信的那个。
// 它只决定「打勾还是打叉」—— 界面仍并列展示全部主张，不替学习者下结论。
type Reference struct {
	Answer string `db:"answer"`
	Source string `db:"source"`
}

// resolveOrder 是参考答案的信任顺序，SQL 与内存判定共用这一份定义。
var resolveOrder = []string{"ai_verdict", "community_vote", "bank_label"}

// ResolveReference 从一组主张里选出参考答案；一条主张都没有时返回 nil。
func ResolveReference(claims []Claim) *Reference {
	for _, want := range resolveOrder {
		for _, c := range claims {
			if c.Source == want {
				return &Reference{Answer: c.Answer, Source: c.Source}
			}
		}
	}
	return nil
}

// Status 是一道题做得怎样：「一题一格」的画面用，不带题干。
type Status struct {
	ID          int64 `db:"id"`
	ExternalNo  int   `db:"external_no"`
	LastCorrect *bool `db:"last_correct"` // nil = 没做过
	Bookmarked  bool  `db:"bookmarked"`
	Retired     bool  `db:"retired"`
	// Offset 是这道题在题目列表里的位置（与 ListFilter.Offset 同一种数法）；不在列表里的停用题为 nil
	Offset *int `db:"-"`
}

// Member 是集合里的一道题，只带定位要用的。
type Member struct {
	ID       int64 `db:"id"`
	Retired  bool  `db:"retired"`
	Featured bool  `db:"featured"`
}

// Term 是题目用到的一个术语。
type Term struct {
	ID       int64             `db:"id"`
	Slug     string            `db:"slug"`
	Names    map[string]string `db:"-"`
	NamesRaw []byte            `db:"names"`
}

// Detail 是单题详情。
type Detail struct {
	Summary
	BankSlug string
	// SourceLocale 是题库正文的语言。⭐ 界面靠它把「没有译文」与
	// 「请求的就是源语言」区分开 —— 只看 Localized 两者都是 false。
	SourceLocale string
	Reference    *Reference
	DataIssue    *string
	Warnings     []string
	Choices      []Choice
	Claims       []Claim
	Explanations []Explanation
	// Explanation 是按请求语言从 Explanations 里挑出的一份，规则同选项点评；没有解析时为 nil。
	Explanation *PickedText
	Tags        []Tag
	// Terms 是这题用到的术语，最多 maxTerms 个，越专门的越靠前。
	Terms []Term
}

// ListFilter 是列表查询的筛选条件。
// Mode 为 wrong/unsure/unseen 时是个人化过滤，必须同时给 AccountID。
type ListFilter struct {
	TagIDs        []int64
	OnlyContested bool
	OnlyEnriched  bool
	Mode          string
	AccountID     userid.UserID

	// ---- P9 出题入口（第 4 步）----
	// Session 非 nil = 只要这一套卷子（单套题库是空串，所以必须用指针区分「没给」）。
	Session *string
	// NoFrom / NoTo 原题号区间（含两端），0 = 不限。
	NoFrom, NoTo int
	// AnyTagIDs 命中任意一个即可（并集）。⚠️ 与 TagIDs（交集）是两回事。
	AnyTagIDs []int64
	// WithinTagIDs 命中其中任意一个，并且满足其余条件：与 AnyTagIDs 取交集。
	WithinTagIDs []int64
	// TermID > 0 = 只要这个术语出现过的题。
	TermID int64
	// OnlyBookmarked 只要该账号收藏了的题（个人化，需要 AccountID）。
	OnlyBookmarked bool
	// RetiredItem 非空 = 只要靠这一样停用的东西才答得出的题（currency 条目的 key）。
	RetiredItem string
	// LessonKey 非空 = 只要归在这一课的题（只是沾边的不算）。
	LessonKey string
	// FeaturedOnly = 只要精选的题。
	FeaturedOnly bool
	// WithRetired：把停用的题也取回来，占着它原来的位置。给「一题一格」与定位用，⛔ 不改变集合有多大。
	WithRetired bool
	// Seed 非 nil = 按种子固定打乱。与 Mode=due 互斥（复习队列按到期时间排）。
	Seed *int64
	// Take > 0 = 集合只取排序后的前 Take 题（4.4 一轮 10 题）。
	Take int
	// Locale 是希望拿到的语言。空串 = 只要源语言，⛔ 不查 i18n 表。
	Locale string
	Limit  int
	Offset int
}

// admits：这道题在不在集合里。停用的题缺省不在，只有两种集合收它：按停用的东西取的、自己收藏的。
func (f ListFilter) admits(retired bool) bool {
	return !retired || f.OnlyBookmarked || f.RetiredItem != ""
}

// Page 是一页题目。
type Page struct {
	Items  []Summary
	Total  int
	Limit  int
	Offset int
}
